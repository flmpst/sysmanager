#include "libsysmgr/dbusclient.h"
#include <QDBusConnection>
#include <QDBusReply>
#include <QDBusError>

namespace SysMgr {

static const QString s_service  = QStringLiteral("org.flmp.SysManager");
static const QString s_path     = QStringLiteral("/org/flmp/SysManager");
static const QString s_iface    = QStringLiteral("org.flmp.SysManager");

DBusClient::DBusClient(QObject *parent) : QObject(parent) {}

bool DBusClient::connected() const { return m_connected; }

void DBusClient::connectToDaemon()
{
    auto bus = QDBusConnection::sessionBus();
    if (!bus.isConnected()) {
        emit errorOccurred(QStringLiteral("No session bus available"));
        return;
    }

    QDBusMessage msg = QDBusMessage::createMethodCall(
        QStringLiteral("org.freedesktop.DBus"),
        QStringLiteral("/org/freedesktop/DBus"),
        QStringLiteral("org.freedesktop.DBus"),
        QStringLiteral("NameHasOwner"));
    msg << s_service;
    QDBusReply<bool> reply = bus.call(msg);
    if (!reply.isValid() || !reply.value()) {
        emit errorOccurred(QStringLiteral("Daemon not running (org.flmp.SysManager)"));
        if (m_connected) { m_connected = false; emit connectedChanged(); }
        return;
    }

    m_iface = new QDBusInterface(s_service, s_path, s_iface, bus, this);
    m_connected = true;
    emit connectedChanged();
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

} // namespace SysMgr
