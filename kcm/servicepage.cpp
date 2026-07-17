#include "servicepage.h"
#include <QVBoxLayout>
#include <QHBoxLayout>
#include <QHeaderView>
#include <QJsonDocument>
#include <QJsonArray>
#include <QJsonObject>
#include <QDBusReply>
#include <QDBusError>
#include <QLabel>
#include <QMessageBox>

ServicePage::ServicePage(QDBusInterface *iface, QWidget *parent)
    : QWidget(parent), m_iface(iface)
{
    auto *layout = new QVBoxLayout(this);

    // Toolbar
    auto *toolbar = new QHBoxLayout;
    m_filter = new QLineEdit;
    m_filter->setPlaceholderText("Filter services...");
    connect(m_filter, &QLineEdit::textChanged, this, [this]() { refresh(); });

    m_refreshBtn = new QPushButton("Refresh");
    connect(m_refreshBtn, &QPushButton::clicked, this, &ServicePage::refresh);

    toolbar->addWidget(m_filter, 1);
    toolbar->addWidget(m_refreshBtn);
    layout->addLayout(toolbar);

    // Tree
    m_tree = new QTreeWidget;
    m_tree->setColumnCount(5);
    m_tree->setHeaderLabels({"Name", "Status", "Boot", "Masked", "Description"});
    m_tree->setRootIsDecorated(false);
    m_tree->setAlternatingRowColors(true);
    m_tree->header()->setStretchLastSection(true);
    m_tree->header()->setSectionResizeMode(0, QHeaderView::Interactive);
    m_tree->setSelectionMode(QAbstractItemView::SingleSelection);
    connect(m_tree, &QTreeWidget::itemSelectionChanged, this, &ServicePage::updateButtons);
    layout->addWidget(m_tree, 1);

    // Action buttons
    auto *actions = new QHBoxLayout;
    actions->addStretch();
    m_startBtn = new QPushButton("Start");
    connect(m_startBtn, &QPushButton::clicked, this, [this]() { runServiceAction("start"); });
    m_stopBtn = new QPushButton("Stop");
    connect(m_stopBtn, &QPushButton::clicked, this, [this]() { runServiceAction("stop"); });
    m_enableBtn = new QPushButton("Enable");
    connect(m_enableBtn, &QPushButton::clicked, this, [this]() { runServiceAction("enable"); });
    m_disableBtn = new QPushButton("Disable");
    connect(m_disableBtn, &QPushButton::clicked, this, [this]() { runServiceAction("disable"); });
    m_maskBtn = new QPushButton("Mask");
    connect(m_maskBtn, &QPushButton::clicked, this, [this]() { runServiceAction("mask"); });
    m_unmaskBtn = new QPushButton("Unmask");
    connect(m_unmaskBtn, &QPushButton::clicked, this, [this]() { runServiceAction("unmask"); });

    actions->addWidget(m_startBtn);
    actions->addWidget(m_stopBtn);
    actions->addWidget(m_enableBtn);
    actions->addWidget(m_disableBtn);
    actions->addWidget(m_maskBtn);
    actions->addWidget(m_unmaskBtn);
    layout->addLayout(actions);

    updateButtons();
}

void ServicePage::refresh()
{
    if (!m_iface) return;
    m_iface->call("DaemonReload");
    QDBusReply<QString> reply = m_iface->call("ListServices");
    if (!reply.isValid()) return;

    m_services.clear();
    m_tree->clear();

    QJsonArray arr = QJsonDocument::fromJson(reply.value().toUtf8()).array();
    QString filter = m_filter->text().toLower();

    for (const auto &v : arr) {
        QJsonObject obj = v.toObject();
        ServiceInfo si;
        si.name = obj["name"].toString();
        si.enabled = obj["enabled"].toBool();
        si.running = obj["running"].toBool();
        si.masked = obj["masked"].toBool();
        si.description = obj["description"].toString();

        if (!filter.isEmpty() &&
            !si.name.contains(filter, Qt::CaseInsensitive) &&
            !si.description.contains(filter, Qt::CaseInsensitive))
            continue;

        auto *item = new QTreeWidgetItem;
        item->setText(0, si.name);
        item->setText(1, si.running ? "● running" : "○ stopped");
        item->setText(2, si.enabled ? "enabled" : "disabled");
        item->setText(3, si.masked ? "yes" : "no");
        item->setText(4, si.description);
        item->setData(0, Qt::UserRole, si.name);
        m_tree->addTopLevelItem(item);
        m_services.append(si);
    }

    emit serviceCountChanged(m_tree->topLevelItemCount());
    updateButtons();
}

void ServicePage::runServiceAction(const QString &action)
{
    auto *item = m_tree->currentItem();
    if (!item) return;
    QString name = item->data(0, Qt::UserRole).toString();

    // Begin tx + add action + commit
    QDBusReply<QString> txReply = m_iface->call("BeginTransaction");
    if (!txReply.isValid()) {
        QMessageBox::warning(this, "Error", "BeginTransaction failed: " + txReply.error().message());
        return;
    }
    QString txId = txReply.value();

    m_iface->call("AddAction", txId, action, name, "{}");

    QDBusReply<QString> preview = m_iface->call("Preview", txId);
    if (preview.isValid() && !preview.value().isEmpty()) {
        auto *mb = new QMessageBox(this);
        mb->setWindowTitle("Preview");
        mb->setText(action + " " + name + "?");
        mb->setDetailedText(preview.value());
        mb->setStandardButtons(QMessageBox::Ok | QMessageBox::Cancel);
        if (mb->exec() != QMessageBox::Ok) {
            m_iface->call("CancelTransaction", txId);
            return;
        }
    }

    QDBusReply<QString> result = m_iface->call("Commit", txId);
    if (result.isValid()) {
        refresh();
    } else {
        QMessageBox::warning(this, "Error", "Commit failed: " + result.error().message());
    }
}

void ServicePage::updateButtons()
{
    bool hasSelection = m_tree->currentItem() != nullptr;
    bool running = false, enabled = false, masked = false;
    if (hasSelection) {
        QString name = m_tree->currentItem()->data(0, Qt::UserRole).toString();
        for (const auto &si : m_services) {
            if (si.name == name) {
                running = si.running;
                enabled = si.enabled;
                masked = si.masked;
                break;
            }
        }
    }
    m_startBtn->setEnabled(hasSelection && !running && !masked);
    m_stopBtn->setEnabled(hasSelection && running);
    m_enableBtn->setEnabled(hasSelection && !enabled && !masked);
    m_disableBtn->setEnabled(hasSelection && enabled && !masked);
    m_maskBtn->setEnabled(hasSelection && !masked);
    m_unmaskBtn->setEnabled(hasSelection && masked);
}
