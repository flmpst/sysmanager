#include "kcm_sysmanager.h"
#include "servicepage.h"
#include "historypage.h"

#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusReply>
#include <QJsonDocument>
#include <QJsonObject>

K_PLUGIN_CLASS_WITH_JSON(KCMSysManager, "kcm_sysmanager.json")

#include "kcm_sysmanager.moc"

KCMSysManager::KCMSysManager(QWidget *parent, const QVariantList &args)
    : KCModule(parent, args)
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

    m_tabs = new QTabWidget(this);

    // --- Dashboard tab ---
    auto *dashWidget = new QWidget;
    auto *dashLayout = new QVBoxLayout(dashWidget);

    auto *sysGroup = new QGroupBox("System");
    auto *sysForm = new QFormLayout(sysGroup);
    m_hostname = new QLabel("—");
    sysForm->addRow("Hostname:", m_hostname);
    m_kernel = new QLabel("—");
    sysForm->addRow("Kernel:", m_kernel);
    m_os = new QLabel("—");
    sysForm->addRow("OS:", m_os);
    dashLayout->addWidget(sysGroup);

    auto *cpuGroup = new QGroupBox("CPU");
    auto *cpuForm = new QFormLayout(cpuGroup);
    m_cpuModel = new QLabel("—");
    cpuForm->addRow("Model:", m_cpuModel);
    m_cpuCores = new QLabel("—");
    cpuForm->addRow("Cores/Threads:", m_cpuCores);
    dashLayout->addWidget(cpuGroup);

    auto *memGroup = new QGroupBox("Memory");
    auto *memForm = new QFormLayout(memGroup);
    m_memory = new QLabel("—");
    memForm->addRow("Usage:", m_memory);
    dashLayout->addWidget(memGroup);
    dashLayout->addStretch();

    m_tabs->addTab(dashWidget, "Dashboard");

    // --- Services tab ---
    m_servicePage = new ServicePage(m_iface, this);
    m_tabs->addTab(m_servicePage, "Services");

    // --- History tab ---
    m_historyPage = new HistoryPage(m_iface, this);
    m_tabs->addTab(m_historyPage, "History");

    auto *layout = new QVBoxLayout(this);
    layout->addWidget(m_tabs);

    connect(m_servicePage, &ServicePage::serviceCountChanged, this, [this](int count) {
        m_tabs->setTabText(1, QString("Services (%1)").arg(count));
    });

    load();
}

KCMSysManager::~KCMSysManager() = default;

void KCMSysManager::load()
{
    if (!m_iface) return;

    QDBusReply<QString> reply = m_iface->call("SystemStatus");
    if (!reply.isValid()) {
        m_hostname->setText("(daemon unreachable)");
        return;
    }

    QJsonObject status = QJsonDocument::fromJson(reply.value().toUtf8()).object();

    auto sys = status["system"].toObject();
    m_hostname->setText(sys["hostname"].toString());
    m_kernel->setText(sys["kernel"].toString());
    m_os->setText(sys["os"].toString());

    auto cpu = status["cpu"].toObject();
    m_cpuModel->setText(cpu["model"].toString());
    m_cpuCores->setText(QString("%1 cores / %2 threads")
                         .arg(cpu["cores"].toInt())
                         .arg(cpu["threads"].toInt()));

    auto mem = status["memory"].toObject();
    double totalKB = mem["total_kb"].toDouble();
    double availKB = mem["avail_kb"].toDouble();
    double usage = (totalKB > 0) ? (100.0 * (totalKB - availKB) / totalKB) : 0.0;
    m_memory->setText(QString("%1% used (%2 MB free)")
                       .arg(qRound(usage))
                       .arg(qRound(availKB / 1024.0)));

    m_servicePage->refresh();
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
