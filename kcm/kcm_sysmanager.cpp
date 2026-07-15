// KCM plugin for SysManager.
// Requires KF6 KCMUtils. Stub for now.

#include <KQuickConfigModule>
#include <QUrl>

class KCMSysManager : public KQuickConfigModule
{
    Q_OBJECT

public:
    KCMSysManager(QObject *parent, const KPluginMetaData &data)
        : KQuickConfigModule(parent, data)
    {
        setMainScript(QUrl(QStringLiteral("qrc:/kcm/qml/KcmHost.qml")));
    }
};

K_PLUGIN_CLASS_WITH_JSON(KCMSysManager, "kcm_sysmanager.json")

#include "kcm_sysmanager.moc"
