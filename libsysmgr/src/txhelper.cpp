#include "libsysmgr/txhelper.h"
#include "libsysmgr/dbusclient.h"

namespace SysMgr {

TxHelper::TxHelper(DBusClient *client, QObject *parent)
    : QObject(parent), m_client(client) {}

void TxHelper::begin()
{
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
    if (m_txId.isEmpty()) {
        setError(QStringLiteral("No active transaction"));
        return;
    }
    if (!m_client->addAction(m_txId, type, target, params)) {
        setError(QStringLiteral("AddAction failed"));
    }
}

void TxHelper::preview()
{
    if (m_txId.isEmpty()) {
        setError(QStringLiteral("No active transaction"));
        return;
    }
    m_client->preview(m_txId);
}

void TxHelper::commit()
{
    if (m_txId.isEmpty()) {
        setError(QStringLiteral("No active transaction"));
        return;
    }
    m_client->commit(m_txId);
    m_txId.clear();
    m_busy = false;
    emit busyChanged();
}

void TxHelper::cancel()
{
    if (!m_txId.isEmpty())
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
