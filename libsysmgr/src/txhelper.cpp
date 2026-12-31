#include "libsysmgr/txhelper.h"
#include "libsysmgr/dbusclient.h"

namespace SysMgr {

TxHelper::TxHelper(QObject *parent)
    : QObject(parent) {}

TxHelper::TxHelper(DBusClient *client, QObject *parent)
    : QObject(parent), m_client(client) {}

void TxHelper::setClient(DBusClient *client)
{
    if (m_client == client)
        return;
    m_client = client;
    emit clientChanged();
}

void TxHelper::begin()
{
    if (!m_client) {
        setError(QStringLiteral("No DBusClient attached"));
        return;
    }
    if (m_busy) return;
    m_busy = true;
    emit busyChanged();
    m_lastError.clear();
    emit errorChanged();
    m_txId = m_client->beginTransaction();
    if (m_txId.isEmpty()) {
        setError(QStringLiteral("Failed to begin transaction"));
    }
}

void TxHelper::addAction(const QString &type, const QString &target,
                         const QString &params)
{
    if (!m_client || m_txId.isEmpty()) {
        setError(QStringLiteral("No active transaction"));
        return;
    }
    if (!m_client->addAction(m_txId, type, target, params)) {
        setError(QStringLiteral("AddAction failed"));
    }
}

void TxHelper::preview()
{
    if (!m_client || m_txId.isEmpty()) {
        setError(QStringLiteral("No active transaction"));
        return;
    }
    QString diff = m_client->preview(m_txId);
    if (diff.isEmpty()) {
        setError(QStringLiteral("Preview failed"));
        return;
    }
    emit previewReady(diff);
}

void TxHelper::commit()
{
    if (!m_client || m_txId.isEmpty()) {
        setError(QStringLiteral("No active transaction"));
        return;
    }
    QString res = m_client->commit(m_txId);
    m_txId.clear();
    m_busy = false;
    emit busyChanged();
    if (res.isEmpty()) {
        setError(QStringLiteral("Commit failed"));
        return;
    }
    emit committed();
}

void TxHelper::cancel()
{
    if (m_client && !m_txId.isEmpty())
        m_client->cancelTransaction(m_txId);
    m_txId.clear();
    m_busy = false;
    emit busyChanged();
    emit cancelled();
}

void TxHelper::setError(const QString &msg)
{
    m_lastError = msg;
    emit errorChanged();
    m_busy = false;
    emit busyChanged();
}

} // namespace SysMgr
