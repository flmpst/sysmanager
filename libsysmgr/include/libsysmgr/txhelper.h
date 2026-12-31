#ifndef SYSMGR_TXHELPER_H
#define SYSMGR_TXHELPER_H

#include <QObject>
#include <QJsonArray>

namespace SysMgr {

class DBusClient;

class TxHelper : public QObject
{
    Q_OBJECT
    Q_PROPERTY(SysMgr::DBusClient *client READ client WRITE setClient NOTIFY clientChanged)
    Q_PROPERTY(bool busy READ busy NOTIFY busyChanged)
    Q_PROPERTY(QString lastError READ lastError NOTIFY errorChanged)

public:
    explicit TxHelper(QObject *parent = nullptr);
    explicit TxHelper(DBusClient *client, QObject *parent = nullptr);

    DBusClient *client() const { return m_client; }
    void setClient(DBusClient *client);

    bool busy() const { return m_busy; }
    QString lastError() const { return m_lastError; }

    Q_INVOKABLE void begin();
    Q_INVOKABLE void addAction(const QString &type, const QString &target,
                               const QString &params = QString());
    Q_INVOKABLE void preview();
    Q_INVOKABLE void commit();
    Q_INVOKABLE void cancel();

signals:
    void clientChanged();
    void busyChanged();
    void errorChanged();
    void previewReady(const QString &diffJson);
    void committed();
    void cancelled();

private:
    DBusClient *m_client = nullptr;
    QString m_txId;
    bool m_busy = false;
    QString m_lastError;

    void setError(const QString &msg);
};

} // namespace SysMgr

#endif
