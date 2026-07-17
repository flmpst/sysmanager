#ifndef SYSMGR_HISTORYPAGE_H
#define SYSMGR_HISTORYPAGE_H

#include <QWidget>
#include <QTableWidget>
#include <QPushButton>
#include <QDBusInterface>
#include <QVBoxLayout>
#include <QJsonArray>
#include <QJsonObject>

class HistoryPage : public QWidget
{
    Q_OBJECT

public:
    explicit HistoryPage(QDBusInterface *iface, QWidget *parent = nullptr);
    void refresh();

private:
    QDBusInterface *m_iface;
    QTableWidget *m_table;
    QPushButton *m_refreshBtn;

    void populateTable(const QJsonArray &txs);
    void showDetails(const QString &txId);
};

#endif
