#include "libsysmgr/systeminfo.h"
#include <QJsonDocument>
#include <QJsonObject>

namespace SysMgr {

SystemInfo::SystemInfo(QObject *parent) : QObject(parent) {}

void SystemInfo::parse(const QString &json)
{
    m_status = QJsonDocument::fromJson(json.toUtf8()).object();
    emit changed();
}

QString SystemInfo::hostname() const
{
    return m_status[QStringLiteral("system")].toObject()[QStringLiteral("hostname")].toString();
}

QString SystemInfo::kernel() const
{
    return m_status[QStringLiteral("system")].toObject()[QStringLiteral("kernel")].toString();
}

QString SystemInfo::os() const
{
    return m_status[QStringLiteral("system")].toObject()[QStringLiteral("os")].toString();
}

QString SystemInfo::cpuModel() const
{
    return m_status[QStringLiteral("cpu")].toObject()[QStringLiteral("model")].toString();
}

int SystemInfo::cpuCores() const
{
    return m_status[QStringLiteral("cpu")].toObject()[QStringLiteral("cores")].toInt();
}

int SystemInfo::cpuThreads() const
{
    return m_status[QStringLiteral("cpu")].toObject()[QStringLiteral("threads")].toInt();
}

double SystemInfo::memoryTotalKB() const
{
    return m_status[QStringLiteral("memory")].toObject()[QStringLiteral("total_kb")].toDouble();
}

double SystemInfo::memoryAvailKB() const
{
    return m_status[QStringLiteral("memory")].toObject()[QStringLiteral("avail_kb")].toDouble();
}

double SystemInfo::memoryUsage() const
{
    double total = memoryTotalKB();
    if (total <= 0) return 0.0;
    return 100.0 * (total - memoryAvailKB()) / total;
}

} // namespace SysMgr
