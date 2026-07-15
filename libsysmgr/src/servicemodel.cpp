#include "libsysmgr/servicemodel.h"
#include <QJsonDocument>
#include <QJsonArray>
#include <QJsonObject>

namespace SysMgr {

ServiceModel::ServiceModel(QObject *parent) : QAbstractListModel(parent) {}

int ServiceModel::rowCount(const QModelIndex &) const
{
    return m_filtered.isEmpty() ? m_all.size() : m_filtered.size();
}

QVariant ServiceModel::data(const QModelIndex &index, int role) const
{
    if (!index.isValid()) return {};
    int idx = m_filtered.isEmpty() ? index.row() : m_filtered[index.row()];
    if (idx < 0 || idx >= m_all.size()) return {};
    const auto &s = m_all[idx];
    switch (role) {
    case NameRole:        return s.name;
    case EnabledRole:     return s.enabled;
    case RunningRole:     return s.running;
    case MaskedRole:      return s.masked;
    case DescriptionRole: return s.description;
    }
    return {};
}

QHash<int, QByteArray> ServiceModel::roleNames() const
{
    QHash<int, QByteArray> r;
    r[NameRole]        = QByteArrayLiteral("name");
    r[EnabledRole]     = QByteArrayLiteral("enabled");
    r[RunningRole]     = QByteArrayLiteral("running");
    r[MaskedRole]      = QByteArrayLiteral("masked");
    r[DescriptionRole] = QByteArrayLiteral("description");
    return r;
}

void ServiceModel::load(const QString &json)
{
    beginResetModel();
    m_all.clear();
    QJsonArray arr = QJsonDocument::fromJson(json.toUtf8()).array();
    for (const auto &v : arr) {
        QJsonObject obj = v.toObject();
        ServiceInfo s;
        s.name        = obj[QStringLiteral("name")].toString();
        s.enabled     = obj[QStringLiteral("enabled")].toBool();
        s.running     = obj[QStringLiteral("running")].toBool();
        s.masked      = obj[QStringLiteral("masked")].toBool();
        s.description = obj[QStringLiteral("description")].toString();
        m_all.append(s);
    }
    rebuildFilter();
    endResetModel();
    emit countChanged();
}

ServiceInfo ServiceModel::get(int row) const
{
    int idx = m_filtered.isEmpty() ? row : m_filtered[row];
    if (idx >= 0 && idx < m_all.size())
        return m_all[idx];
    return {};
}

void ServiceModel::setFilterText(const QString &text)
{
    if (m_filter == text) return;
    m_filter = text;
    beginResetModel();
    rebuildFilter();
    endResetModel();
    emit filterChanged();
}

void ServiceModel::rebuildFilter()
{
    m_filtered.clear();
    if (m_filter.isEmpty()) return;
    for (int i = 0; i < m_all.size(); ++i) {
        if (m_all[i].name.contains(m_filter, Qt::CaseInsensitive) ||
            m_all[i].description.contains(m_filter, Qt::CaseInsensitive))
            m_filtered.append(i);
    }
}

} // namespace SysMgr
