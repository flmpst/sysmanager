#include "historypage.h"

#include <QDBusReply>
#include <QJsonDocument>
#include <QHeaderView>
#include <QHBoxLayout>
#include <QLabel>
#include <QMessageBox>

HistoryPage::HistoryPage(QDBusInterface *iface, QWidget *parent)
    : QWidget(parent)
    , m_iface(iface)
{
    auto *layout = new QVBoxLayout(this);

    auto *topBar = new QHBoxLayout;
    auto *title = new QLabel("<b>Transaction History</b>");
    topBar->addWidget(title);
    topBar->addStretch();
    m_refreshBtn = new QPushButton("Refresh");
    connect(m_refreshBtn, &QPushButton::clicked, this, &HistoryPage::refresh);
    topBar->addWidget(m_refreshBtn);
    layout->addLayout(topBar);

    m_table = new QTableWidget(0, 5, this);
    m_table->setHorizontalHeaderLabels({"ID", "Created", "Status", "Actions", ""});
    m_table->horizontalHeader()->setStretchLastSection(false);
    m_table->horizontalHeader()->setSectionResizeMode(0, QHeaderView::ResizeToContents);
    m_table->horizontalHeader()->setSectionResizeMode(1, QHeaderView::ResizeToContents);
    m_table->horizontalHeader()->setSectionResizeMode(2, QHeaderView::ResizeToContents);
    m_table->horizontalHeader()->setSectionResizeMode(3, QHeaderView::Stretch);
    m_table->horizontalHeader()->setSectionResizeMode(4, QHeaderView::ResizeToContents);
    m_table->setSelectionBehavior(QAbstractItemView::SelectRows);
    m_table->setEditTriggers(QAbstractItemView::NoEditTriggers);
    layout->addWidget(m_table);
}

void HistoryPage::refresh()
{
    if (!m_iface) return;

    QDBusReply<QString> reply = m_iface->call("History");
    if (!reply.isValid()) return;

    QJsonArray txs = QJsonDocument::fromJson(reply.value().toUtf8()).array();
    populateTable(txs);
}

void HistoryPage::populateTable(const QJsonArray &txs)
{
    m_table->setRowCount(0);

    for (int i = 0; i < txs.size(); ++i) {
        QJsonObject tx = txs[i].toObject();
        int row = m_table->rowCount();
        m_table->insertRow(row);

        QString id = tx["id"].toString();
        QString status = tx["status"].toString();
        QString created = tx["created_at"].toString();
        created.replace(QChar('T'), QChar(' '));
        if (int idx = created.lastIndexOf('+'); idx > 0)
            created.truncate(idx);
        if (int idx = created.lastIndexOf('-'); idx > 10)
            created.truncate(idx);
        if (int idx = created.lastIndexOf('.'); idx > 0)
            created.truncate(idx);

        QJsonArray actions = tx["actions"].toArray();
        QStringList actionStrs;
        for (const auto &a : actions) {
            QJsonObject act = a.toObject();
            actionStrs << QString("%1 %2").arg(act["type"].toString(), act["target"].toString());
        }

        m_table->setItem(row, 0, new QTableWidgetItem(id));
        m_table->setItem(row, 1, new QTableWidgetItem(created));
        m_table->setItem(row, 2, new QTableWidgetItem(status));
        m_table->setItem(row, 3, new QTableWidgetItem(actionStrs.join(", ")));

        if (status == "committed") {
            auto *rollbackBtn = new QPushButton("Rollback");
            int txRow = row;
            QString txId = id;
            connect(rollbackBtn, &QPushButton::clicked, this, [this, txId, txRow]() {
                QMessageBox::StandardButton reply = QMessageBox::question(
                    this, "Rollback Transaction",
                    QString("Rollback transaction %1?").arg(txId),
                    QMessageBox::Yes | QMessageBox::No);
                if (reply == QMessageBox::Yes) {
                    QDBusReply<QString> r = m_iface->call("RollbackTransaction", txId);
                    if (r.isValid())
                        refresh();
                }
            });
            m_table->setCellWidget(row, 4, rollbackBtn);
        }
    }
}
