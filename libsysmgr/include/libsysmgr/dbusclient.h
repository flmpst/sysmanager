#ifndef SYSMGR_DBUSCLIENT_H
#define SYSMGR_DBUSCLIENT_H

#include <QObject>
#include <QDBusInterface>
#include <QVariantList>
#include <QStringList>

namespace SysMgr {

class DBusClient : public QObject
{
    Q_OBJECT
    Q_PROPERTY(bool connected READ connected NOTIFY connectedChanged)

public:
    explicit DBusClient(QObject *parent = nullptr);

    bool connected() const;

    Q_INVOKABLE void connectToDaemon();
    Q_INVOKABLE void refreshStatus();
    Q_INVOKABLE void refreshServices();

    Q_INVOKABLE QString callMethod(const QString &method);
    Q_INVOKABLE QString callMethodArgs(const QString &method, const QVariantList &args);
    Q_INVOKABLE bool callVoid(const QString &method, const QVariantList &args = {});
    Q_INVOKABLE QStringList availableTimezones() const;

    Q_INVOKABLE QString beginTransaction();
    Q_INVOKABLE bool addAction(const QString &txId, const QString &type,
                               const QString &target, const QString &params = QString());
    Q_INVOKABLE QString preview(const QString &txId);
    Q_INVOKABLE QString commit(const QString &txId);
    Q_INVOKABLE void cancelTransaction(const QString &txId);

signals:
    void connectedChanged();
    void statusReceived(const QString &json);
    void servicesReceived(const QString &json);
    void transactionStarted(const QString &txId);
    void previewReady(const QString &diffJson);
    void commitDone(const QString &resultJson);
    void errorOccurred(const QString &message);

private:
    QDBusInterface *m_iface = nullptr;
    bool m_connected = false;
};

} // namespace SysMgr

#endif
