#ifndef SYSMGR_SERVICEMODEL_H
#define SYSMGR_SERVICEMODEL_H

#include <QAbstractListModel>
#include <QJsonArray>
#include <QJsonObject>
#include <QVector>

namespace SysMgr {

struct ServiceInfo {
    QString name;
    bool enabled = false;
    bool running = false;
    bool masked = false;
    QString description;
};

class ServiceModel : public QAbstractListModel
{
    Q_OBJECT
    Q_PROPERTY(int count READ rowCount NOTIFY countChanged)
    Q_PROPERTY(QString filterText READ filterText WRITE setFilterText NOTIFY filterChanged)

public:
    enum Roles {
        NameRole = Qt::UserRole + 1,
        EnabledRole,
        RunningRole,
        MaskedRole,
        DescriptionRole,
    };

    explicit ServiceModel(QObject *parent = nullptr);

    int rowCount(const QModelIndex &parent = {}) const override;
    QVariant data(const QModelIndex &index, int role) const override;
    QHash<int, QByteArray> roleNames() const override;

    Q_INVOKABLE void load(const QString &json);
    Q_INVOKABLE ServiceInfo get(int row) const;

    QString filterText() const { return m_filter; }
    void setFilterText(const QString &text);

signals:
    void countChanged();
    void filterChanged();

private:
    QVector<ServiceInfo> m_all;
    QVector<int> m_filtered;
    QString m_filter;
    void rebuildFilter();
};

} // namespace SysMgr

#endif
