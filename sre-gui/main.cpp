// sre-gui — SysManager Recovery Environment GUI.
// Qt6 Widgets, software rendering (-platform linuxfb), evdev mouse/keyboard.
// English UI: linuxfb font rendering of CJK needs a full fontconfig stack.
#include <QApplication>
#include <QStackedWidget>
#include <QListWidget>
#include <QListWidgetItem>
#include <QPushButton>
#include <QLabel>
#include <QVBoxLayout>
#include <QHBoxLayout>
#include <QPlainTextEdit>
#include <QMessageBox>
#include <QProcess>
#include <QFile>
#include <QDir>
#include <QJsonDocument>
#include <QJsonArray>
#include <QJsonObject>
#include <QSqlDatabase>
#include <QSqlQuery>
#include <QSqlError>
#include <QDateTime>
#include <functional>

static const char *kMountPoint = "/mnt";

class SreWindow : public QWidget {
    Q_OBJECT
public:
    SreWindow() {
        setWindowTitle("SysManager Recovery");
        auto *root = new QVBoxLayout(this);
        root->setContentsMargins(16, 16, 16, 16);
        root->setSpacing(10);

        m_status = new QLabel("SysManager Recovery Environment");
        m_status->setStyleSheet(
            "QLabel { background: #1c1f26; color: #e6e6e6; padding: 10px; "
            "border-radius: 6px; font-size: 15px; font-weight: bold; }");
        root->addWidget(m_status);

        m_stack = new QStackedWidget;
        root->addWidget(m_stack, 1);

        m_buttons = new QHBoxLayout;
        m_buttons->addStretch();
        root->addLayout(m_buttons);

        buildPages();
        setStyleSheet(
            "QWidget { background: #12141a; color: #d7dae0; font-size: 14px; }"
            "QListWidget { background: #171a21; border: 1px solid #2a2f3a; border-radius: 6px; }"
            "QListWidget::item { padding: 10px; }"
            "QListWidget::item:selected { background: #2d5a88; }"
            "QPushButton { background: #2a2f3a; border: 1px solid #3a4150; border-radius: 6px; padding: 8px 18px; }"
            "QPushButton:pressed { background: #2d5a88; }"
            "QPlainTextEdit { background: #0d0f13; border: 1px solid #2a2f3a; border-radius: 6px; font-family: monospace; }");
        showPartitions();
    }

    void buildPages() {}

private slots:
    void showPartitions() {
        auto *list = new QListWidget;
        list->addItem("Scanning partitions...");
        m_stack->addWidget(list);
        m_stack->setCurrentWidget(list);
        setButtons({});
        setStatus("Select the system partition (btrfs required for snapshots)");

        QProcess p;
        p.start("blkid", {"-o", "export"});
        p.waitForFinished(5000);
        list->clear();
        QString dev, fs, label;
        auto flush = [&]() {
            if (dev.isEmpty() || fs.isEmpty()) return;
            auto *item = new QListWidgetItem(QString("%1   [%2] %3").arg(dev, fs, label));
            item->setData(Qt::UserRole, dev);
            item->setData(Qt::UserRole + 1, fs);
            list->addItem(item);
            dev.clear(); fs.clear(); label.clear();
        };
        for (const auto &line : p.readAllStandardOutput().split('\n')) {
            if (line.startsWith("DEVNAME=")) dev = QString::fromUtf8(line.mid(8));
            else if (line.startsWith("TYPE=")) fs = QString::fromUtf8(line.mid(5));
            else if (line.startsWith("LABEL=")) label = QString::fromUtf8(line.mid(6));
            else if (line.trimmed().isEmpty()) flush();
        }
        flush();
        // btrfs first
        for (int i = 0; i < list->count(); ++i) {
            if (list->item(i)->data(Qt::UserRole + 1).toString() == "btrfs" && i > 0) {
                auto *item = list->takeItem(i);
                list->insertItem(0, item);
            }
        }
        list->addItem(new QListWidgetItem("Rescan"));
        list->addItem(new QListWidgetItem("Reboot"));
        connect(list, &QListWidget::itemActivated, this, [this, list](QListWidgetItem *item) {
            QString t = item->text();
            if (t == "Rescan") { showPartitions(); return; }
            if (t == "Reboot") { confirmReboot(); return; }
            mountPartition(item->data(Qt::UserRole).toString());
        });
        connect(list, &QListWidget::itemClicked, this, [list](QListWidgetItem *item) {
            emit list->itemActivated(item);
        });
    }

    void mountPartition(const QString &dev) {
        setStatus(QString("Mounting %1 at /mnt ...").arg(dev));
        QDir().mkpath(kMountPoint);
        runSync("umount", {kMountPoint}); // best effort
        auto [ok, out] = runSync("mount", {dev, kMountPoint});
        if (!ok) {
            setStatus(QString("Mount failed: %1").arg(out));
            return;
        }
        m_root = kMountPoint;
        m_snapDir = findSnapshotsDir(m_root);
        setStatus(m_snapDir.isEmpty()
            ? QString("%1 mounted — no snapshots found on it").arg(dev)
            : QString("%1 mounted — snapshots ready").arg(dev));
        showMenu();
    }

    void showMenu() {
        auto *list = new QListWidget;
        struct Entry { QString text; const char *id; };
        QVector<Entry> entries;
        int offlineCount = pendingOfflineUpdateCount();
        if (offlineCount > 0)
            entries.append(Entry{QString("Apply FMPM v2 offline update (%1 package(s))").arg(offlineCount), "offline-update"});
        if (!m_snapDir.isEmpty())
            entries.append(Entry{"Roll back to a snapshot", "rollback"});
        entries.append(Entry{"View transactions", "txs"});
        entries.append(Entry{"Repair boot", "boot"});
        entries.append(Entry{"Repair packages (essential set)", "pkgs"});
        entries.append(Entry{"View logs", "logs"});
        entries.append(Entry{"Reboot", "reboot"});
        for (const auto &e : entries) {
            auto *item = new QListWidgetItem(e.text);
            item->setData(Qt::UserRole, e.id);
            list->addItem(item);
        }
        m_stack->addWidget(list);
        m_stack->setCurrentWidget(list);
        setButtons({});
        QString summary = lastChangeSummary();
        if (!summary.isEmpty())
            setStatus(summary + " — 'Roll back to a snapshot' restores the state before it");
        connect(list, &QListWidget::itemActivated, this, [this](QListWidgetItem *item) {
            dispatch(item->data(Qt::UserRole).toString());
        });
        connect(list, &QListWidget::itemClicked, this, [list](QListWidgetItem *item) {
            emit list->itemActivated(item);
        });
    }

    void dispatch(const QString &id) {
        if (id == "offline-update") applyOfflineUpdate();
        else if (id == "rollback") showSnapshots();
        else if (id == "txs") showTransactions();
        else if (id == "boot") repairBoot();
        else if (id == "pkgs") repairPackages();
        else if (id == "logs") showLogs();
        else if (id == "reboot") confirmReboot();
    }

    // "Why am I here": summarize the most recent transaction so the user
    // immediately sees the likely culprit (e.g. a broken update).
    QString lastChangeSummary() {
        QString dbPath = m_root + "/var/lib/sysmanager/journal.db";
        QSqlDatabase db = QSqlDatabase::addDatabase("QSQLITE", "sre-summary");
        db.setDatabaseName(dbPath);
        QString out;
        if (db.open()) {
            QSqlQuery q(db);
            q.exec("SELECT id, status, reason, actions, created_at FROM transactions ORDER BY created_at DESC LIMIT 1");
            if (q.next()) {
                out = "last change: " + q.value(1).toString() + " at "
                    + q.value(4).toString().left(19).replace('T', ' ');
                QString reason = q.value(2).toString();
                if (!reason.isEmpty()) out += " (" + reason + ")";
                QJsonArray acts = QJsonDocument::fromJson(q.value(3).toString().toUtf8()).array();
                int installs = 0, removals = 0, others = 0;
                for (const auto &a : acts) {
                    QString t = a.toObject()["type"].toString();
                    if (t == "install") installs++;
                    else if (t == "remove") removals++;
                    else others++;
                }
                QStringList parts;
                if (installs) parts << QString("%1 installed").arg(installs);
                if (removals) parts << QString("%1 removed").arg(removals);
                if (others) parts << QString("%1 other changes").arg(others);
                if (!parts.isEmpty()) out += " — " + parts.join(", ");
            }
            db.close();
        }
        QSqlDatabase::removeDatabase("sre-summary");
        return out;
    }

    void showSnapshots() {
        QFile f(m_snapDir + "/snapshots.json");
        if (!f.open(QIODevice::ReadOnly)) {
            setStatus("Cannot read snapshots.json");
            return;
        }
        QJsonArray arr = QJsonDocument::fromJson(f.readAll()).array();

        auto *list = new QListWidget;
        for (const auto &v : arr) {
            QJsonObject s = v.toObject();
            QString id = s["id"].toString();
            QString desc = s["description"].toString();
            QString when = s["created_at"].toString().left(19).replace('T', ' ');
            QString tag = s["auto"].toBool() ? " (auto)" : "";
            auto *item = new QListWidgetItem(QString("%1%2 — %3 — %4").arg(id, tag, when, desc));
            item->setData(Qt::UserRole, id);
            item->setData(Qt::UserRole + 1, s["subvol"].toString());
            item->setData(Qt::UserRole + 2, s["snapshot_dir"].toString());
            list->insertItem(0, item); // newest first (file is oldest→newest)
        }
        m_stack->addWidget(list);
        m_stack->setCurrentWidget(list);
        setStatus("Select a snapshot to restore");
        setButtons({{"Back", [this]() { showMenu(); }}});
        connect(list, &QListWidget::itemActivated, this, [this](QListWidgetItem *item) {
            confirmRollback(item);
        });
        connect(list, &QListWidget::itemClicked, this, [list](QListWidgetItem *item) {
            emit list->itemActivated(item);
        });
    }

    void confirmRollback(QListWidgetItem *item) {
        QString id = item->data(Qt::UserRole).toString();
        auto ret = QMessageBox::question(this, "Roll back",
            QString("Roll back the system to %1?\n\nThe current system state will be replaced.").arg(id),
            QMessageBox::Yes | QMessageBox::No, QMessageBox::No);
        if (ret != QMessageBox::Yes) return;

        QString subvol = item->data(Qt::UserRole + 1).toString();
        QString snapDir = item->data(Qt::UserRole + 2).toString();
        // remap recorded absolute paths onto the mountpoint
        subvol = m_root + subvol;
        snapDir = m_root + snapDir;
        QString tmp = subvol + ".restore-tmp";

        setStatus("Rolling back...");
        QCoreApplication::processEvents();

        auto [ok1, out1] = runSync("btrfs", {"subvolume", "snapshot", snapDir, tmp});
        if (!ok1) { setStatus("Snapshot failed: " + out1); return; }
        runSync("mv", {subvol, subvol + ".old"});
        auto [ok3, out3] = runSync("mv", {tmp, subvol});
        if (!ok3) {
            runSync("mv", {subvol + ".old", subvol});
            runSync("btrfs", {"subvolume", "delete", tmp});
            setStatus("Rename failed, restored original: " + out3);
            return;
        }
        runSync("btrfs", {"subvolume", "delete", subvol + ".old"});
        setStatus("Rollback complete — reboot into the restored system");
    }

    void showTransactions() {
        QString dbPath = m_root + "/var/lib/sysmanager/journal.db";
        auto *text = new QPlainTextEdit;
        text->setReadOnly(true);
        QSqlDatabase db = QSqlDatabase::addDatabase("QSQLITE", "sre");
        db.setDatabaseName(dbPath);
        QString body;
        if (!db.open()) {
            body = "Cannot open journal at " + dbPath + "\n(" + db.lastError().text() + ")";
        } else {
            QSqlQuery q(db);
            q.exec("SELECT id, status, reason, actions, created_at FROM transactions ORDER BY created_at DESC");
            while (q.next()) {
                body += q.value(0).toString() + "  [" + q.value(1).toString() + "]\n";
                body += "  " + q.value(4).toString().left(19).replace('T', ' ');
                QString reason = q.value(2).toString();
                if (!reason.isEmpty()) body += "  reason: " + reason;
                body += "\n";
                QJsonArray acts = QJsonDocument::fromJson(q.value(3).toString().toUtf8()).array();
                for (const auto &a : acts) {
                    QJsonObject act = a.toObject();
                    body += "    - " + act["type"].toString() + " " + act["target"].toString() + "\n";
                }
                body += "\n";
            }
            db.close();
        }
        QSqlDatabase::removeDatabase("sre");
        if (body.isEmpty()) body = "(no transactions)";
        text->setPlainText(body);
        showTextPage("Transactions (read-only)", text);
    }

    void showLogs() {
        QString out;
        auto [ok, jout] = runSync("journalctl",
            {"--root=" + m_root, "-b", "-1", "-p", "err", "--no-pager", "-n", "100"});
        if (ok && !jout.isEmpty()) out = jout;
        if (out.isEmpty()) {
            for (const char *f : {"/var/log/syslog", "/var/log/messages", "/var/log/dmesg"}) {
                auto [ok2, o2] = runSync("tail", {"-n", "50", m_root + f});
                if (ok2 && !o2.isEmpty())
                    out += QString("== %1 ==\n%2\n").arg(f, o2);
            }
        }
        if (out.isEmpty()) out = "no logs found (journald logs need journalctl in the rootfs)";
        auto *text = new QPlainTextEdit;
        text->setReadOnly(true);
        text->setPlainText(out);
        showTextPage("Previous boot errors", text);
    }

    void repairBoot() {
        QString log;
        log += runStep("bootctl", {"install"});
        if (QFile::exists(m_root + "/usr/bin/mkinitrd"))
            log += runStep("mkinitrd", {"--all"});
        else if (QFile::exists(m_root + "/usr/bin/mkinitcpio"))
            log += runStep("mkinitcpio", {"-P"});
        else if (QFile::exists(m_root + "/usr/bin/dracut"))
            log += runStep("dracut", {"--regenerate-all", "--force"});
        auto *text = new QPlainTextEdit;
        text->setReadOnly(true);
        text->setPlainText(log);
        showTextPage("Repair boot", text);
    }

    void repairPackages() {
        QStringList essentials = {"glibc", "systemd", "dbus"};
        QVector<QStringList> steps;
        if (QFile::exists(m_root + "/usr/bin/fmpm"))
            for (const auto &p : essentials) steps.append({"fmpm", "reinstall", p});
        else if (QFile::exists(m_root + "/usr/bin/pacman"))
            steps.append(QStringList{"pacman", "-S", "--noconfirm"} + essentials);
        else if (QFile::exists(m_root + "/usr/bin/apt-get"))
            for (const auto &p : essentials) steps.append({"apt-get", "install", "--reinstall", "-y", p});
        if (steps.isEmpty()) {
            setStatus("No supported package manager found on the system");
            return;
        }
        QString log;
        for (const auto &s : steps) log += runStep(s.first(), s.mid(1));
        auto *text = new QPlainTextEdit;
        text->setReadOnly(true);
        text->setPlainText(log);
        showTextPage("Repair packages", text);
    }

    int pendingOfflineUpdateCount() const {
        QFile f(m_root + "/var/lib/fmpm/offline-plan.json");
        if (!f.open(QIODevice::ReadOnly)) return 0;
        auto doc = QJsonDocument::fromJson(f.readAll());
        if (!doc.isObject()) return 0;
        return doc.object().value("packages").toArray().size();
    }

    void applyOfflineUpdate() {
        auto *view = new QPlainTextEdit;
        view->setReadOnly(true);
        m_stack->addWidget(view);
        m_stack->setCurrentWidget(view);
        setStatus("Applying staged FMPM v2 offline update...");
        setButtons({});
        QApplication::processEvents();

        auto [ok, out] = runSync("fmpm", {"--root", m_root, "apply-offline"});
        if (!ok && out.contains("not found")) {
            auto res = runSync("chroot", {m_root, "fmpm", "apply-offline"});
            ok = res.first;
            out = res.second;
        }
        view->setPlainText(out.isEmpty() ? (ok ? "Offline update applied cleanly." : "Offline update failed.") : out);
        setStatus(ok ? "FMPM v2 offline update complete — ready to reboot"
                     : "Offline update failed — use 'Roll back to a snapshot' to recover");
        setButtons({{"Reboot", [this]() { confirmReboot(); }}, {"Back", [this]() { showMenu(); }}});
    }

    void confirmReboot() {
        auto ret = QMessageBox::question(this, "Reboot", "Reboot now?",
            QMessageBox::Yes | QMessageBox::No, QMessageBox::No);
        if (ret == QMessageBox::Yes)
            runSync("reboot", {});
    }

private:
    QLabel *m_status;
    QStackedWidget *m_stack;
    QHBoxLayout *m_buttons;
    QString m_root;
    QString m_snapDir;

    void setStatus(const QString &msg) { m_status->setText(msg); }

    void setButtons(const QVector<QPair<QString, std::function<void()>>> &defs) {
        QLayoutItem *child;
        while ((child = m_buttons->takeAt(0)) != nullptr) {
            delete child->widget();
            delete child;
        }
        m_buttons->addStretch();
        for (const auto &d : defs) {
            auto *btn = new QPushButton(d.first);
            connect(btn, &QPushButton::clicked, this, d.second);
            m_buttons->addWidget(btn);
        }
    }

    void showTextPage(const QString &title, QPlainTextEdit *text) {
        setStatus(title);
        m_stack->addWidget(text);
        m_stack->setCurrentWidget(text);
        setButtons({{"Back", [this]() { showMenu(); }}});
    }

    std::pair<bool, QString> runSync(const QString &cmd, const QStringList &args) {
        QProcess p;
        p.start(cmd, args);
        if (!p.waitForStarted(3000)) return {false, cmd + ": not found"};
        p.waitForFinished(120000);
        QString out = QString::fromLocal8Bit(p.readAllStandardOutput() + p.readAllStandardError()).trimmed();
        return {p.exitCode() == 0, out};
    }

    QString runStep(const QString &cmd, const QStringList &args) {
        QString head = "$ chroot " + m_root + " " + cmd + " " + args.join(' ') + "\n";
        QProcess p;
        p.start("chroot", QStringList{m_root, cmd} + args);
        if (!p.waitForStarted(3000)) return head + "  not found\n";
        p.waitForFinished(300000);
        QString out = QString::fromLocal8Bit(p.readAllStandardOutput() + p.readAllStandardError()).trimmed();
        QString tail = p.exitCode() == 0 ? "  ok\n" : QString("  failed (exit %1)\n").arg(p.exitCode());
        return head + (out.isEmpty() ? "" : "  " + out.replace("\n", "\n  ") + "\n") + tail;
    }

    static QString findSnapshotsDir(const QString &root) {
        if (QFile::exists(root + "/.snapshots/snapshots.json"))
            return root + "/.snapshots";
        QDir d(root);
        for (const auto &sub : d.entryList(QDir::Dirs | QDir::NoDotAndDotDot)) {
            QString cand = root + "/" + sub + "/.snapshots";
            if (QFile::exists(cand + "/snapshots.json"))
                return cand;
        }
        return {};
    }
};

int main(int argc, char **argv) {
    QApplication app(argc, argv);
    SreWindow w;
    w.showFullScreen();
    return app.exec();
}

#include "main.moc"
