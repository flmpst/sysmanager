#include "snapshotpage.h"

#include <QVBoxLayout>
#include <QHBoxLayout>
#include <QHeaderView>
#include <QJsonDocument>
#include <QJsonArray>
#include <QJsonObject>
#include <QDBusReply>
#include <QInputDialog>
#include <QMessageBox>
#include <QDateTime>

SnapshotPage::SnapshotPage(QDBusInterface *iface, QWidget *parent)
    : QWidget(parent), m_iface(iface)
{
    auto *layout = new QVBoxLayout(this);

    auto *toolbar = new QHBoxLayout;
    toolbar->addStretch();
    m_refreshBtn = new QPushButton(QStringLiteral("Refresh"));
    connect(m_refreshBtn, &QPushButton::clicked, this, &SnapshotPage::refresh);
    toolbar->addWidget(m_refreshBtn);
    layout->addLayout(toolbar);

    m_tree = new QTreeWidget;
    m_tree->setColumnCount(4);
    m_tree->setHeaderLabels({QStringLiteral("ID"), QStringLiteral("Created"),
                             QStringLiteral("Subvolume"), QStringLiteral("Description")});
    m_tree->setRootIsDecorated(false);
    m_tree->setAlternatingRowColors(true);
    m_tree->setSelectionMode(QAbstractItemView::SingleSelection);
    m_tree->header()->setStretchLastSection(true);
    connect(m_tree, &QTreeWidget::itemSelectionChanged, this, &SnapshotPage::updateButtons);
    layout->addWidget(m_tree, 1);

    auto *actions = new QHBoxLayout;
    actions->addStretch();
    m_createBtn = new QPushButton(QStringLiteral("Create..."));
    connect(m_createBtn, &QPushButton::clicked, this, [this]() {
        bool ok = false;
        QString desc = QInputDialog::getText(this, QStringLiteral("Create Snapshot"),
                                             QStringLiteral("Description:"), QLineEdit::Normal,
                                             QStringLiteral("manual snapshot"), &ok);
        if (!ok) return;
        QDBusReply<QString> reply = m_iface->call(QStringLiteral("CreateSnapshot"), desc);
        if (reply.isValid()) {
            refresh();
        } else {
            QMessageBox::warning(this, QStringLiteral("Error"),
                                 QStringLiteral("CreateSnapshot failed: %1").arg(reply.error().message()));
        }
    });
    m_deleteBtn = new QPushButton(QStringLiteral("Delete"));
    connect(m_deleteBtn, &QPushButton::clicked, this, [this]() {
        QString id = selectedSnapshotId();
        if (id.isEmpty()) return;
        auto reply = QMessageBox::question(this, QStringLiteral("Delete Snapshot"),
                                           QStringLiteral("Delete snapshot %1?").arg(id),
                                           QMessageBox::Yes | QMessageBox::No);
        if (reply != QMessageBox::Yes) return;
        QDBusReply<void> r = m_iface->call(QStringLiteral("DeleteSnapshot"), id);
        if (r.isValid()) {
            refresh();
        } else {
            QMessageBox::warning(this, QStringLiteral("Error"),
                                 QStringLiteral("DeleteSnapshot failed: %1").arg(r.error().message()));
        }
    });
    m_rollbackBtn = new QPushButton(QStringLiteral("Rollback"));
    connect(m_rollbackBtn, &QPushButton::clicked, this, [this]() {
        QString id = selectedSnapshotId();
        QString subvol = selectedSnapshotSubvol();
        if (id.isEmpty()) return;
        auto reply = QMessageBox::warning(this, QStringLiteral("Rollback Snapshot"),
                                          QStringLiteral("Roll back %1 to snapshot %2?\n\n"
                                                         "The current state of the subvolume will be replaced.")
                                              .arg(subvol, id),
                                          QMessageBox::Yes | QMessageBox::No, QMessageBox::No);
        if (reply != QMessageBox::Yes) return;
        QDBusReply<void> r = m_iface->call(QStringLiteral("RollbackSnapshot"), id);
        if (r.isValid()) {
            QMessageBox::information(this, QStringLiteral("Rollback"),
                                     QStringLiteral("Snapshot %1 applied.").arg(id));
            refresh();
        } else {
            QMessageBox::warning(this, QStringLiteral("Error"),
                                 QStringLiteral("RollbackSnapshot failed: %1").arg(r.error().message()));
        }
    });

    actions->addWidget(m_createBtn);
    actions->addWidget(m_deleteBtn);
    actions->addWidget(m_rollbackBtn);
    layout->addLayout(actions);

    updateButtons();
}

QString SnapshotPage::selectedSnapshotId() const
{
    auto *item = m_tree->currentItem();
    if (!item) return QString();
    return item->data(0, Qt::UserRole).toString();
}

QString SnapshotPage::selectedSnapshotSubvol() const
{
    auto *item = m_tree->currentItem();
    if (!item) return QString();
    return item->text(2);
}

void SnapshotPage::updateButtons()
{
    bool hasSelection = m_tree->currentItem() != nullptr;
    m_deleteBtn->setEnabled(hasSelection);
    m_rollbackBtn->setEnabled(hasSelection);
}

void SnapshotPage::refresh()
{
    if (!m_iface) return;
    QDBusReply<QString> reply = m_iface->call(QStringLiteral("ListSnapshots"));
    if (!reply.isValid()) return;

    m_tree->clear();

    QJsonArray arr = QJsonDocument::fromJson(reply.value().toUtf8()).array();
    for (const auto &v : arr) {
        QJsonObject obj = v.toObject();
        QString id = obj[QStringLiteral("id")].toString();
        QString subvol = obj[QStringLiteral("subvol")].toString();
        QString desc = obj[QStringLiteral("description")].toString();

        QString createdRaw = obj[QStringLiteral("created_at")].toString();
        QDateTime created = QDateTime::fromString(createdRaw, Qt::ISODate);
        QString createdStr = created.isValid() ? created.toString(QStringLiteral("yyyy-MM-dd HH:mm:ss")) : createdRaw;

        auto *item = new QTreeWidgetItem;
        item->setText(0, id);
        item->setText(1, createdStr);
        item->setText(2, subvol);
        item->setText(3, desc);
        item->setData(0, Qt::UserRole, id);
        m_tree->addTopLevelItem(item);
    }

    emit snapshotCountChanged(m_tree->topLevelItemCount());
    updateButtons();
}
