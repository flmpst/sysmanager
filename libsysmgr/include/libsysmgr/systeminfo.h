#ifndef SYSMGR_SYSTEMINFO_H
#define SYSMGR_SYSTEMINFO_H

#include <QObject>
#include <QJsonObject>

namespace SysMgr {

class SystemInfo : public QObject
{
    Q_OBJECT
    Q_PROPERTY(QString hostname READ hostname NOTIFY changed)
    Q_PROPERTY(QString kernel READ kernel NOTIFY changed)
    Q_PROPERTY(QString os READ os NOTIFY changed)
    Q_PROPERTY(QString cpuModel READ cpuModel NOTIFY changed)
    Q_PROPERTY(int cpuCores READ cpuCores NOTIFY changed)
    Q_PROPERTY(int cpuThreads READ cpuThreads NOTIFY changed)
    Q_PROPERTY(double memoryTotalKB READ memoryTotalKB NOTIFY changed)
    Q_PROPERTY(double memoryAvailKB READ memoryAvailKB NOTIFY changed)
    Q_PROPERTY(double memoryUsage READ memoryUsage NOTIFY changed)

public:
    explicit SystemInfo(QObject *parent = nullptr);

    Q_INVOKABLE void parse(const QString &json);

    QString hostname() const;
    QString kernel() const;
    QString os() const;
    QString cpuModel() const;
    int cpuCores() const;
    int cpuThreads() const;
    double memoryTotalKB() const;
    double memoryAvailKB() const;
    double memoryUsage() const;

signals:
    void changed();

private:
    QJsonObject m_status;
};

} // namespace SysMgr

#endif
