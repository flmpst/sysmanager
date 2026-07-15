#include <QGuiApplication>
#include <QQmlApplicationEngine>
#include <QQmlContext>
#include <QDir>

#include "libsysmgr/dbusclient.h"
#include "libsysmgr/servicemodel.h"
#include "libsysmgr/systeminfo.h"
#include "libsysmgr/txhelper.h"

int main(int argc, char *argv[])
{
    QGuiApplication app(argc, argv);
    app.setApplicationName(QStringLiteral("SysManager"));
    app.setApplicationVersion(QStringLiteral("0.5"));

    qmlRegisterType<SysMgr::DBusClient>("SysMgr", 1, 0, "DBusClient");
    qmlRegisterType<SysMgr::ServiceModel>("SysMgr", 1, 0, "ServiceModel");
    qmlRegisterType<SysMgr::SystemInfo>("SysMgr", 1, 0, "SystemInfo");
    qmlRegisterType<SysMgr::TxHelper>("SysMgr", 1, 0, "TxHelper");

    QQmlApplicationEngine engine;

    // Make shared QML components importable via "SysMgr" module
    QString qmlDir = QStringLiteral(LIBSYMGR_QML_DIR);
    engine.addImportPath(qmlDir);

    engine.load(QUrl(QStringLiteral("qrc:/Shell.qml")));
    if (engine.rootObjects().isEmpty())
        return -1;

    return app.exec();
}
