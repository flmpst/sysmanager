import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import SysMgr 1.0

Rectangle {
    property var serviceModel: null
    property var dbus: null
    property var tx: null

    color: "#12141a"

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 20
        spacing: 12

        RowLayout {
            Layout.fillWidth: true

            Label {
                text: "系统服务 (systemd)"
                color: "#eceff4"
                font.pixelSize: 22
                font.bold: true
            }

            Item { Layout.fillWidth: true }

            TextField {
                id: searchField
                placeholderText: "过滤服务名称或描述..."
                Layout.minimumWidth: 240
                onTextChanged: if (serviceModel) serviceModel.filterText = text
            }

            Button {
                text: "Reload"
                onClicked: if (dbus) { dbus.callVoid("DaemonReload"); dbus.refreshServices() }
            }

            Button {
                text: "刷新"
                onClicked: if (dbus) dbus.refreshServices()
            }
        }

        Rectangle {
            color: "#161922"
            border.color: "#252a38"
            border.width: 1
            radius: 8
            Layout.fillWidth: true
            Layout.fillHeight: true

            ScrollView {
                anchors.fill: parent
                anchors.margins: 6
                clip: true

                ListView {
                    id: serviceListView
                    model: serviceModel
                    spacing: 4

                    delegate: ServiceRow {
                        width: serviceListView.width
                        svcName: name
                        svcEnabled: enabled
                        svcRunning: running
                        svcMasked: masked
                        svcDescription: description

                        onEnableRequested: (n) => runAction("enable", n)
                        onDisableRequested: (n) => runAction("disable", n)
                    }
                }
            }
        }
    }

    function runAction(type, name) {
        if (!tx) return
        tx.begin()
        tx.addAction(type, name, "{}")
        tx.preview()
    }
}
