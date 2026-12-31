#include "kcm_sysmanager.h"
#include "servicepage.h"
#include "historypage.h"
#include "snapshotpage.h"

#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusReply>
#include <QJsonDocument>
#include <QJsonObject>
#include <QJsonArray>

K_PLUGIN_CLASS_WITH_JSON(KCMSysManager, "kcm_sysmanager.json")

#include "kcm_sysmanager.moc"

KCMSysManager::KCMSysManager(QObject *parent, const KPluginMetaData &data)
    : KCModule(parent, data)
{
    setButtons(KCModule::Default | KCModule::Apply);

    // Try session bus first, fall back to system bus (daemon auto-switches when root)
    auto session = QDBusConnection::sessionBus();
    QDBusMessage ping = QDBusMessage::createMethodCall(
        QStringLiteral("org.flmp.SysManager"),
        QStringLiteral("/org/flmp/SysManager"),
        QStringLiteral("org.freedesktop.DBus.Introspectable"),
        QStringLiteral("Introspect"));
    QDBusReply<QString> pingReply = session.call(ping);
    QDBusConnection::BusType busType = pingReply.isValid()
        ? QDBusConnection::SessionBus
        : QDBusConnection::SystemBus;

    auto bus = (busType == QDBusConnection::SessionBus)
        ? QDBusConnection::sessionBus()
        : QDBusConnection::systemBus();
    m_iface = new QDBusInterface(
        QStringLiteral("org.flmp.SysManager"),
        QStringLiteral("/org/flmp/SysManager"),
        QStringLiteral("org.flmp.SysManager"),
        bus, this);

    m_tabs = new QTabWidget(widget());

    // --- Dashboard tab ---
    auto *dashWidget = new QWidget;
    auto *dashLayout = new QVBoxLayout(dashWidget);

    auto *sysGroup = new QGroupBox(QStringLiteral("System"));
    auto *sysForm = new QFormLayout(sysGroup);
    m_hostname = new QLabel(QStringLiteral("—"));
    sysForm->addRow(QStringLiteral("Hostname:"), m_hostname);
    m_kernel = new QLabel(QStringLiteral("—"));
    sysForm->addRow(QStringLiteral("Kernel:"), m_kernel);
    m_os = new QLabel(QStringLiteral("—"));
    sysForm->addRow(QStringLiteral("OS:"), m_os);
    dashLayout->addWidget(sysGroup);

    auto *cpuGroup = new QGroupBox(QStringLiteral("CPU"));
    auto *cpuForm = new QFormLayout(cpuGroup);
    m_cpuModel = new QLabel(QStringLiteral("—"));
    cpuForm->addRow(QStringLiteral("Model:"), m_cpuModel);
    m_cpuCores = new QLabel(QStringLiteral("—"));
    cpuForm->addRow(QStringLiteral("Cores/Threads:"), m_cpuCores);
    dashLayout->addWidget(cpuGroup);

    auto *memGroup = new QGroupBox(QStringLiteral("Memory"));
    auto *memForm = new QFormLayout(memGroup);
    m_memory = new QLabel(QStringLiteral("—"));
    memForm->addRow(QStringLiteral("Usage:"), m_memory);
    dashLayout->addWidget(memGroup);

    auto *gpuGroup = new QGroupBox(QStringLiteral("GPU"));
    auto *gpuForm = new QFormLayout(gpuGroup);
    m_gpu = new QLabel(QStringLiteral("—"));
    m_gpu->setWordWrap(true);
    gpuForm->addRow(QStringLiteral("Device:"), m_gpu);
    dashLayout->addWidget(gpuGroup);

    auto *stateGroup = new QGroupBox(QStringLiteral("System State"));
    auto *stateForm = new QFormLayout(stateGroup);
    m_snapshots = new QLabel(QStringLiteral("—"));
    stateForm->addRow(QStringLiteral("Snapshots:"), m_snapshots);
    m_lastTx = new QLabel(QStringLiteral("—"));
    m_lastTx->setWordWrap(true);
    stateForm->addRow(QStringLiteral("Last transaction:"), m_lastTx);
    dashLayout->addWidget(stateGroup);

    auto *healthGroup = new QGroupBox(QStringLiteral("Health"));
    auto *healthForm = new QFormLayout(healthGroup);
    m_health = new QLabel(QStringLiteral("—"));
    m_health->setWordWrap(true);
    healthForm->addRow(QStringLiteral("Diagnostics:"), m_health);
    dashLayout->addWidget(healthGroup);
    dashLayout->addStretch();

    m_tabs->addTab(dashWidget, QStringLiteral("Dashboard"));

    // --- Services tab ---
    m_servicePage = new ServicePage(m_iface, widget());
    m_tabs->addTab(m_servicePage, QStringLiteral("Services"));

    // --- Snapshots tab ---
    m_snapshotPage = new SnapshotPage(m_iface, widget());
    m_tabs->addTab(m_snapshotPage, QStringLiteral("Snapshots"));

    // --- History tab ---
    m_historyPage = new HistoryPage(m_iface, widget());
    m_tabs->addTab(m_historyPage, QStringLiteral("History"));

    auto *layout = new QVBoxLayout(widget());
    layout->addWidget(m_tabs);

    connect(m_servicePage, &ServicePage::serviceCountChanged, this, [this](int count) {
        m_tabs->setTabText(1, QStringLiteral("Services (%1)").arg(count));
    });
    connect(m_snapshotPage, &SnapshotPage::snapshotCountChanged, this, [this](int count) {
        m_tabs->setTabText(2, QStringLiteral("Snapshots (%1)").arg(count));
    });

    load();
}

KCMSysManager::~KCMSysManager() = default;

void KCMSysManager::load()
{
    if (!m_iface) return;

    QDBusReply<QString> reply = m_iface->call(QStringLiteral("SystemStatus"));
    if (!reply.isValid()) {
        m_hostname->setText(QStringLiteral("(daemon unreachable)"));
        return;
    }

    QJsonObject status = QJsonDocument::fromJson(reply.value().toUtf8()).object();

    auto sys = status[QStringLiteral("system")].toObject();
    m_hostname->setText(sys[QStringLiteral("hostname")].toString());
    m_kernel->setText(sys[QStringLiteral("kernel")].toString());
    m_os->setText(sys[QStringLiteral("os")].toString());

    auto cpu = status[QStringLiteral("cpu")].toObject();
    m_cpuModel->setText(cpu[QStringLiteral("model")].toString());
    m_cpuCores->setText(QStringLiteral("%1 cores / %2 threads")
                         .arg(cpu[QStringLiteral("cores")].toInt())
                         .arg(cpu[QStringLiteral("threads")].toInt()));

    auto mem = status[QStringLiteral("memory")].toObject();
    double totalKB = mem[QStringLiteral("total_kb")].toDouble();
    double availKB = mem[QStringLiteral("avail_kb")].toDouble();
    double usage = (totalKB > 0) ? (100.0 * (totalKB - availKB) / totalKB) : 0.0;
    m_memory->setText(QStringLiteral("%1% used (%2 MB free)")
                       .arg(qRound(usage))
                       .arg(qRound(availKB / 1024.0)));

    auto gpuArr = status[QStringLiteral("gpu")].toArray();
    QStringList gpuNames;
    for (const auto &g : gpuArr) {
        QString model = g.toObject()[QStringLiteral("model")].toString();
        if (!model.isEmpty()) gpuNames << model;
    }
    m_gpu->setText(gpuNames.isEmpty() ? QStringLiteral("none detected") : gpuNames.join(QStringLiteral("; ")));

    // Snapshot count
    QDBusReply<QString> snapReply = m_iface->call(QStringLiteral("ListSnapshots"));
    if (snapReply.isValid()) {
        QJsonArray snaps = QJsonDocument::fromJson(snapReply.value().toUtf8()).array();
        m_snapshots->setText(snaps.isEmpty()
            ? QStringLiteral("none")
            : QStringLiteral("%1 available").arg(snaps.size()));
    } else {
        m_snapshots->setText(QStringLiteral("unavailable"));
    }

    // Last transaction
    QDBusReply<QString> histReply = m_iface->call(QStringLiteral("History"));
    if (histReply.isValid()) {
        QJsonArray txs = QJsonDocument::fromJson(histReply.value().toUtf8()).array();
        if (!txs.isEmpty()) {
            QJsonObject last = txs.first().toObject();
            QJsonArray actions = last[QStringLiteral("actions")].toArray();
            QStringList actionStrs;
            for (const auto &a : actions) {
                QJsonObject act = a.toObject();
                actionStrs << QStringLiteral("%1 %2").arg(act[QStringLiteral("type")].toString(),
                                                          act[QStringLiteral("target")].toString());
            }
            m_lastTx->setText(QStringLiteral("%1 (%2): %3")
                .arg(last[QStringLiteral("id")].toString(),
                     last[QStringLiteral("status")].toString(),
                     actionStrs.join(QStringLiteral(", "))));
        } else {
            m_lastTx->setText(QStringLiteral("none"));
        }
    } else {
        m_lastTx->setText(QStringLiteral("unavailable"));
    }

    // Health diagnostics
    QDBusReply<QString> diagReply = m_iface->call(QStringLiteral("Diagnose"));
    if (diagReply.isValid()) {
        QJsonArray problems = QJsonDocument::fromJson(diagReply.value().toUtf8()).array();
        if (problems.isEmpty()) {
            m_health->setText(QStringLiteral("✓ all checks passed"));
        } else {
            QStringList items;
            for (const auto &p : problems) {
                QJsonObject prob = p.toObject();
                QString sev = prob[QStringLiteral("severity")].toString();
                QString icon = sev == QStringLiteral("error") ? QStringLiteral("✗")
                             : sev == QStringLiteral("warning") ? QStringLiteral("!")
                             : QStringLiteral("i");
                QString line = QStringLiteral("%1 %2: %3")
                    .arg(icon, prob[QStringLiteral("module_id")].toString(),
                         prob[QStringLiteral("title")].toString());
                QString hint = prob[QStringLiteral("fix_hint")].toString();
                if (!hint.isEmpty())
                    line += QStringLiteral(" (%1)").arg(hint);
                items << line;
            }
            m_health->setText(items.join(QStringLiteral("\n")));
        }
    } else {
        m_health->setText(QStringLiteral("unavailable"));
    }

    m_servicePage->refresh();
    m_snapshotPage->refresh();
    m_historyPage->refresh();
    setNeedsSave(false);
}

void KCMSysManager::save()
{
    // Read-only KCM — all changes go through transactions immediately
    setNeedsSave(false);
}

void KCMSysManager::defaults()
{
    load();
}
