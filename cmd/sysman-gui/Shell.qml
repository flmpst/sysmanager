import QtQuick 2.15
import QtQuick.Controls 2.15
import QtQuick.Layouts 1.15
import SysMgr 1.0

ApplicationWindow {
    id: app
    title: "SysManager"
    width: 960
    height: 640
    visible: true

    DBusClient {
        id: dbus
        onErrorOccurred: (msg) => statusText.text = "Error: " + msg
        onConnectedChanged: {
            if (connected) {
                dbus.refreshStatus()
                dbus.refreshServices()
            }
        }
    }

    SystemInfo {
        id: sysInfo
    }

    ServiceModel {
        id: serviceModel
    }

    TxHelper {
        id: tx
        onPreviewReady: (diff) => diffDialog.show(diff)
        onCommitted: {
            dbus.refreshServices()
            statusText.text = "Done"
        }
        onErrorChanged: if (lastError !== "") statusText.text = "Error: " + lastError
    }

    Component.onCompleted: dbus.connectToDaemon()

    Connections {
        target: dbus
        onStatusReceived: (json) => sysInfo.parse(json)
        onServicesReceived: (json) => serviceModel.load(json)
    }

    menuBar: MenuBar {
        Menu {
            title: "View"
            MenuItem { text: "Dashboard"; onTriggered: stack.replace("qrc:/pages/DashboardPage.qml") }
            MenuItem { text: "Services"; onTriggered: stack.replace("qrc:/pages/ServicePage.qml") }
        }
    }

    StackLayout {
        id: stack
        anchors.fill: parent
        currentIndex: 0

        DashboardPage {
            sysInfo: sysInfo
        }

        ServicePage {
            serviceModel: serviceModel
            dbus: dbus
            tx: tx
        }
    }

    footer: ToolBar {
        RowLayout {
            anchors.fill: parent
            Label {
                id: statusText
                text: dbus.connected ? "Connected" : "Disconnected"
            }
            Item { Layout.fillWidth: true }
            Button {
                text: "⟳"
                onClicked: {
                    dbus.refreshStatus()
                    dbus.refreshServices()
                }
            }
        }
    }

    // Diff dialog
    Dialog {
        id: diffDialog
        title: "Preview Changes"
        standardButtons: Dialog.Ok | Dialog.Cancel
        width: 600
        height: 400
        modal: true

        function show(diff) {
            diffViewer.parseAndRender(diff)
            open()
        }

        DiffViewer {
            id: diffViewer
            anchors.fill: parent
        }

        onAccepted: tx.commit()
        onRejected: tx.cancel()
    }
}
