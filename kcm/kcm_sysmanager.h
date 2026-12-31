#ifndef SYSMGR_KCM_H
#define SYSMGR_KCM_H

#include <KCModule>
#include <KPluginFactory>
#include <KPluginMetaData>
#include <QDBusInterface>
#include <QTabWidget>
#include <QLabel>
#include <QVBoxLayout>
#include <QFormLayout>
#include <QGroupBox>

class ServicePage;
class HistoryPage;
class SnapshotPage;

class KCMSysManager : public KCModule
{
    Q_OBJECT

public:
    explicit KCMSysManager(QObject *parent, const KPluginMetaData &data);
    ~KCMSysManager() override;

    void load() override;
    void save() override;
    void defaults() override;

private:
    QDBusInterface *m_iface = nullptr;
    QTabWidget *m_tabs = nullptr;

    QLabel *m_hostname = nullptr;
    QLabel *m_kernel = nullptr;
    QLabel *m_os = nullptr;
    QLabel *m_cpuModel = nullptr;
    QLabel *m_cpuCores = nullptr;
    QLabel *m_memory = nullptr;
    QLabel *m_gpu = nullptr;
    QLabel *m_snapshots = nullptr;
    QLabel *m_lastTx = nullptr;
    QLabel *m_health = nullptr;

    ServicePage *m_servicePage = nullptr;
    HistoryPage *m_historyPage = nullptr;
    SnapshotPage *m_snapshotPage = nullptr;
};

#endif
