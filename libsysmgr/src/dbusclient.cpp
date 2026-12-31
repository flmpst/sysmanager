#include "libsysmgr/dbusclient.h"
#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusReply>
#include <QDBusError>
#include <QDirIterator>
#include <QSet>

namespace SysMgr {

static const QString s_service = QStringLiteral("org.flmp.SysManager");
static const QString s_path    = QStringLiteral("/org/flmp/SysManager");
static const QString s_iface   = QStringLiteral("org.flmp.SysManager");

static bool busHasOwner(const QDBusConnection &bus)
{
    if (!bus.isConnected())
        return false;
    QDBusMessage msg = QDBusMessage::createMethodCall(
        QStringLiteral("org.freedesktop.DBus"),
        QStringLiteral("/org/freedesktop/DBus"),
        QStringLiteral("org.freedesktop.DBus"),
        QStringLiteral("NameHasOwner"));
    msg << s_service;
    QDBusReply<bool> reply = bus.call(msg);
    return reply.isValid() && reply.value();
}

DBusClient::DBusClient(QObject *parent) : QObject(parent) {}

bool DBusClient::connected() const { return m_connected; }

void DBusClient::connectToDaemon()
{
    if (m_iface) {
        m_iface->deleteLater();
        m_iface = nullptr;
    }

    QDBusConnection chosen = QDBusConnection::sessionBus();
    if (!busHasOwner(chosen)) {
        QDBusConnection sysBus = QDBusConnection::systemBus();
        if (busHasOwner(sysBus)) {
            chosen = sysBus;
        } else {
            emit errorOccurred(QStringLiteral("Daemon not running (org.flmp.SysManager)"));
            if (m_connected) {
                m_connected = false;
                emit connectedChanged();
            }
            return;
        }
    }

    m_iface = new QDBusInterface(s_service, s_path, s_iface, chosen, this);
    if (!m_connected) {
        m_connected = true;
        emit connectedChanged();
    }
}

void DBusClient::refreshStatus()
{
    if (!m_iface) return;
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("SystemStatus"));
    if (reply.isValid())
        emit statusReceived(reply.value());
    else
        emit errorOccurred(QStringLiteral("SystemStatus: ") + reply.error().message());
}

void DBusClient::refreshServices()
{
    if (!m_iface) return;
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("ListServices"));
    if (reply.isValid())
        emit servicesReceived(reply.value());
    else
        emit errorOccurred(QStringLiteral("ListServices: ") + reply.error().message());
}

QString DBusClient::callMethod(const QString &method)
{
    return callMethodArgs(method, {});
}

QString DBusClient::callMethodArgs(const QString &method, const QVariantList &args)
{
    if (!m_iface) {
        emit errorOccurred(method + QStringLiteral(": not connected"));
        return {};
    }
    QDBusMessage reply = m_iface->callWithArgumentList(QDBus::Block, method, args);
    if (reply.type() == QDBusMessage::ErrorMessage) {
        emit errorOccurred(method + QStringLiteral(": ") + reply.errorMessage());
        return {};
    }
    if (reply.arguments().isEmpty())
        return {};
    return reply.arguments().first().toString();
}

bool DBusClient::callVoid(const QString &method, const QVariantList &args)
{
    if (!m_iface) {
        emit errorOccurred(method + QStringLiteral(": not connected"));
        return false;
    }
    QDBusMessage reply = m_iface->callWithArgumentList(QDBus::Block, method, args);
    if (reply.type() == QDBusMessage::ErrorMessage) {
        emit errorOccurred(method + QStringLiteral(": ") + reply.errorMessage());
        return false;
    }
    return true;
}

QString DBusClient::beginTransaction()
{
    if (!m_iface) return {};
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("BeginTransaction"));
    if (reply.isValid()) {
        emit transactionStarted(reply.value());
        return reply.value();
    }
    emit errorOccurred(QStringLiteral("BeginTransaction: ") + reply.error().message());
    return {};
}

bool DBusClient::addAction(const QString &txId, const QString &type,
                           const QString &target, const QString &params)
{
    if (!m_iface) return false;
    QString p = params.isEmpty() ? QStringLiteral("{}") : params;
    QDBusReply<void> reply = m_iface->call(QStringLiteral("AddAction"), txId, type, target, p);
    if (!reply.isValid()) {
        emit errorOccurred(QStringLiteral("AddAction: ") + reply.error().message());
        return false;
    }
    return true;
}

QString DBusClient::preview(const QString &txId)
{
    if (!m_iface) return {};
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("Preview"), txId);
    if (reply.isValid()) {
        emit previewReady(reply.value());
        return reply.value();
    }
    emit errorOccurred(QStringLiteral("Preview: ") + reply.error().message());
    return {};
}

QString DBusClient::commit(const QString &txId)
{
    if (!m_iface) return {};
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("Commit"), txId);
    if (reply.isValid()) {
        emit commitDone(reply.value());
        return reply.value();
    }
    emit errorOccurred(QStringLiteral("Commit: ") + reply.error().message());
    return {};
}

void DBusClient::cancelTransaction(const QString &txId)
{
    if (!m_iface) return;
    m_iface->call(QStringLiteral("CancelTransaction"), txId);
}


QStringList DBusClient::availableTimezones() const
{
    const QString zoneDir = QStringLiteral("/usr/share/zoneinfo");
    const QSet<QString> skipTop = {
        QStringLiteral("posix"), QStringLiteral("right"),
        QStringLiteral("SystemV"), QStringLiteral("Etc")
    };
    QSet<QString> seen;
    seen.insert(QStringLiteral("UTC"));

    QDirIterator it(zoneDir, QDir::Files, QDirIterator::Subdirectories);
    const int prefixLen = zoneDir.size() + 1;
    while (it.hasNext()) {
        const QString full = it.next();
        const QString rel = full.mid(prefixLen);
        const int slash = rel.indexOf(QLatin1Char('/'));
        if (slash <= 0)
            continue;
        if (skipTop.contains(rel.left(slash)))
            continue;
        if (rel.endsWith(QStringLiteral(".tab")) || rel.endsWith(QStringLiteral(".zi")))
            continue;
        seen.insert(rel);
    }

    if (seen.size() <= 1) {
        const QStringList fallback = {
            QStringLiteral("Asia/Shanghai"), QStringLiteral("Asia/Tokyo"),
            QStringLiteral("Asia/Singapore"), QStringLiteral("Asia/Hong_Kong"),
            QStringLiteral("Europe/London"), QStringLiteral("Europe/Berlin"),
            QStringLiteral("America/New_York"), QStringLiteral("America/Los_Angeles")
        };
        for (const QString &z : fallback)
            seen.insert(z);
    }

    QStringList out = seen.values();
    out.sort();
    return out;
}

} // namespace SysMgr
