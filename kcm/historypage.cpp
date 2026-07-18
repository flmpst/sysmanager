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
    auto *title = new QLabel(QStringLiteral("<b>Transaction History</b>"));
    topBar->addWidget(title);
    topBar->addStretch();
    m_refreshBtn = new QPushButton(QStringLiteral("Refresh"));
    connect(m_refreshBtn, &QPushButton::clicked, this, &HistoryPage::refresh);
    topBar->addWidget(m_refreshBtn);
    layout->addLayout(topBar);

    m_table = new QTableWidget(0, 5, this);
    m_table->setHorizontalHeaderLabels({QStringLiteral("ID"), QStringLiteral("Created"),
                                        QStringLiteral("Status"), QStringLiteral("Actions"),
                                        QString()});
    m_table->horizontalHeader()->setStretchLastSection(false);
    m_table->horizontalHeader()->setSectionResizeMode(0, QHeaderView::ResizeToContents);
    m_table->horizontalHeader()->setSectionResizeMode(1, QHeaderView::ResizeToContents);
    m_table->horizontalHeader()->setSectionResizeMode(2, QHeaderView::ResizeToContents);
    m_table->horizontalHeader()->setSectionResizeMode(3, QHeaderView::Stretch);
    m_table->horizontalHeader()->setSectionResizeMode(4, QHeaderView::ResizeToContents);
    m_table->setSelectionBehavior(QAbstractItemView::SelectRows);
    m_table->setEditTriggers(QAbstractItemView::NoEditTriggers);
    connect(m_table, &QTableWidget::cellDoubleClicked, this, [this](int row, int) {
        auto *idItem = m_table->item(row, 0);
        if (idItem) showDetails(idItem->text());
    });
    layout->addWidget(m_table);
}

void HistoryPage::refresh()
{
    if (!m_iface) return;

    QDBusReply<QString> reply = m_iface->call(QStringLiteral("History"));
    if (!reply.isValid()) {
        QMessageBox::warning(this, QStringLiteral("Error"),
                             QStringLiteral("History failed: %1").arg(reply.error().message()));
        return;
    }

    QJsonArray txs = QJsonDocument::fromJson(reply.value().toUtf8()).array();
    populateTable(txs);
}

void HistoryPage::showDetails(const QString &txId)
{
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("GetTransaction"), txId);
    if (!reply.isValid()) {
        QMessageBox::warning(this, QStringLiteral("Error"),
                             QStringLiteral("GetTransaction failed: %1").arg(reply.error().message()));
        return;
    }

    QJsonObject tx = QJsonDocument::fromJson(reply.value().toUtf8()).object();
    QStringList lines;
    lines << QStringLiteral("ID: %1").arg(tx[QStringLiteral("id")].toString());
    lines << QStringLiteral("Status: %1").arg(tx[QStringLiteral("status")].toString());
    if (tx.contains(QStringLiteral("reason")))
        lines << QStringLiteral("Reason: %1").arg(tx[QStringLiteral("reason")].toString());
    lines << QStringLiteral("Created: %1").arg(tx[QStringLiteral("created_at")].toString());
    if (tx.contains(QStringLiteral("committed_at")))
        lines << QStringLiteral("Committed: %1").arg(tx[QStringLiteral("committed_at")].toString());
    lines << QString();

    QJsonArray actions = tx[QStringLiteral("actions")].toArray();
    lines << QStringLiteral("Actions (%1):").arg(actions.size());
    for (const auto &a : actions) {
        QJsonObject act = a.toObject();
        QString line = QStringLiteral("  • %1 %2").arg(act[QStringLiteral("type")].toString(),
                                                       act[QStringLiteral("target")].toString());
        QJsonObject params = act[QStringLiteral("params")].toObject();
        if (!params.isEmpty()) {
            QStringList kv;
            for (auto it = params.begin(); it != params.end(); ++it) {
                if (it.key().startsWith(QLatin1Char('_'))) continue;
                QString val = it.value().toString();
                if (val.length() > 60) val = val.left(57) + QStringLiteral("...");
                kv << QStringLiteral("%1=%2").arg(it.key(), val);
            }
            if (!kv.isEmpty())
                line += QStringLiteral("  [%1]").arg(kv.join(QStringLiteral(", ")));
        }
        lines << line;
    }

    // state diff (file-level unified diffs for configs)
    QDBusReply<QString> diffReply = m_iface->call(QStringLiteral("DiffTransaction"), txId);
    if (diffReply.isValid()) {
        QJsonArray entries = QJsonDocument::fromJson(diffReply.value().toUtf8())
                                 .object()[QStringLiteral("entries")].toArray();
        if (!entries.isEmpty()) {
            lines << QString();
            lines << QStringLiteral("Changes:");
            for (const auto &e : entries) {
                QJsonObject entry = e.toObject();
                QString head = QStringLiteral("  %1 %2/%3")
                    .arg(entry[QStringLiteral("type")].toString(),
                         entry[QStringLiteral("component")].toString(),
                         entry[QStringLiteral("key")].toString());
                if (entry.contains(QStringLiteral("field")))
                    head += QStringLiteral(".") + entry[QStringLiteral("field")].toString();
                lines << head;
                QString body = entry[QStringLiteral("body")].toString();
                if (!body.isEmpty()) {
                    for (const auto &bl : body.split(QLatin1Char('\n')))
                        lines << QStringLiteral("    ") + bl;
                }
            }
        }
    }

    auto *mb = new QMessageBox(this);
    mb->setWindowTitle(QStringLiteral("Transaction %1").arg(txId));
    mb->setText(QStringLiteral("Transaction details"));
    mb->setDetailedText(lines.join(QLatin1Char('\n')));
    mb->setStandardButtons(QMessageBox::Ok);
    mb->exec();
}

void HistoryPage::populateTable(const QJsonArray &txs)
{
    m_table->setRowCount(0);

    for (int i = 0; i < txs.size(); ++i) {
        QJsonObject tx = txs[i].toObject();
        int row = m_table->rowCount();
        m_table->insertRow(row);

        QString id = tx[QStringLiteral("id")].toString();
        QString status = tx[QStringLiteral("status")].toString();
        QString created = tx[QStringLiteral("created_at")].toString();
        created.replace(QChar('T'), QChar(' '));
        if (int idx = created.lastIndexOf('+'); idx > 0)
            created.truncate(idx);
        if (int idx = created.lastIndexOf('-'); idx > 10)
            created.truncate(idx);
        if (int idx = created.lastIndexOf('.'); idx > 0)
            created.truncate(idx);

        QJsonArray actions = tx[QStringLiteral("actions")].toArray();
        QStringList actionStrs;
        for (const auto &a : actions) {
            QJsonObject act = a.toObject();
            actionStrs << QStringLiteral("%1 %2").arg(act[QStringLiteral("type")].toString(),
                                                      act[QStringLiteral("target")].toString());
        }

        m_table->setItem(row, 0, new QTableWidgetItem(id));
        m_table->setItem(row, 1, new QTableWidgetItem(created));
        m_table->setItem(row, 2, new QTableWidgetItem(status));
        m_table->setItem(row, 3, new QTableWidgetItem(actionStrs.join(QStringLiteral(", "))));

        if (status == QLatin1String("committed")) {
            auto *rollbackBtn = new QPushButton(QStringLiteral("Rollback"));
            QString txId = id;
            connect(rollbackBtn, &QPushButton::clicked, this, [this, txId]() {
                QMessageBox::StandardButton reply = QMessageBox::question(
                    this, QStringLiteral("Rollback Transaction"),
                    QStringLiteral("Roll back transaction %1?\n\n"
                                   "All actions in this transaction will be reverted in reverse order.")
                        .arg(txId),
                    QMessageBox::Yes | QMessageBox::No, QMessageBox::No);
                if (reply != QMessageBox::Yes) return;
                QDBusReply<void> r = m_iface->call(QStringLiteral("Rollback"), txId);
                if (r.isValid()) {
                    refresh();
                } else {
                    QMessageBox::warning(this, QStringLiteral("Error"),
                                         QStringLiteral("Rollback failed: %1").arg(r.error().message()));
                }
            });
            m_table->setCellWidget(row, 4, rollbackBtn);
        }
    }
}
