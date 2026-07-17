#ifndef SYSMGR_SERVICEPAGE_H
#define SYSMGR_SERVICEPAGE_H

#include <QWidget>
#include <QTreeWidget>
#include <QPushButton>
#include <QLineEdit>
#include <QDBusInterface>

class ServicePage : public QWidget
{
    Q_OBJECT

public:
    explicit ServicePage(QDBusInterface *iface, QWidget *parent = nullptr);

    void refresh();

signals:
    void serviceCountChanged(int count);

private:
    QDBusInterface *m_iface;
    QTreeWidget *m_tree;
    QLineEdit *m_filter;
    QPushButton *m_startBtn;
    QPushButton *m_stopBtn;
    QPushButton *m_enableBtn;
    QPushButton *m_disableBtn;
    QPushButton *m_maskBtn;
    QPushButton *m_unmaskBtn;
    QPushButton *m_refreshBtn;

    struct ServiceInfo {
        QString name;
        bool enabled = false;
        bool running = false;
        bool masked = false;
        QString description;
    };
    QVector<ServiceInfo> m_services;

    void runServiceAction(const QString &action);
    void updateButtons();
};

#endif
