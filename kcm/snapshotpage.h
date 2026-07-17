#ifndef SYSMGR_SNAPSHOTPAGE_H
#define SYSMGR_SNAPSHOTPAGE_H

#include <QWidget>
#include <QTreeWidget>
#include <QPushButton>
#include <QDBusInterface>

class SnapshotPage : public QWidget
{
    Q_OBJECT

public:
    explicit SnapshotPage(QDBusInterface *iface, QWidget *parent = nullptr);

    void refresh();

signals:
    void snapshotCountChanged(int count);

private:
    QDBusInterface *m_iface;
    QTreeWidget *m_tree;
    QPushButton *m_createBtn;
    QPushButton *m_deleteBtn;
    QPushButton *m_rollbackBtn;
    QPushButton *m_refreshBtn;

    QString selectedSnapshotId() const;
    QString selectedSnapshotSubvol() const;
    void updateButtons();
};

#endif
