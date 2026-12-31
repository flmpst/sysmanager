#include <QGuiApplication>
#include <QQmlApplicationEngine>
#include <QQmlContext>
#include <QQuickStyle>
#include <QDir>

#include "libsysmgr/dbusclient.h"
#include "libsysmgr/servicemodel.h"
#include "libsysmgr/systeminfo.h"
#include "libsysmgr/txhelper.h"

int main(int argc, char *argv[])
{
    QGuiApplication app(argc, argv);
    app.setApplicationName(QStringLiteral("SysManager"));
    app.setOrganizationName(QStringLiteral("FlmpLinux"));
    app.setApplicationVersion(QStringLiteral("0.6"));

    if (qEnvironmentVariableIsEmpty("QT_QUICK_CONTROLS_STYLE")) {
        QQuickStyle::setStyle(QStringLiteral("Fusion"));
    }

    qmlRegisterType<SysMgr::DBusClient>("SysMgr", 1, 0, "DBusClient");
    qmlRegisterType<SysMgr::ServiceModel>("SysMgr", 1, 0, "ServiceModel");
    qmlRegisterType<SysMgr::SystemInfo>("SysMgr", 1, 0, "SystemInfo");
    qmlRegisterType<SysMgr::TxHelper>("SysMgr", 1, 0, "TxHelper");

    QQmlApplicationEngine engine;

    // Support both installed QML path and build-tree path
    const QString installedQml = QStringLiteral(LIBSYMGR_INSTALLED_QML_DIR);
    if (QDir(installedQml).exists())
        engine.addImportPath(installedQml);
    const QString devQml = QStringLiteral(LIBSYMGR_QML_DIR);
    if (QDir(devQml).exists())
        engine.addImportPath(devQml);

    engine.load(QUrl(QStringLiteral("qrc:/Shell.qml")));
    if (engine.rootObjects().isEmpty())
        return -1;

    return app.exec();
}
