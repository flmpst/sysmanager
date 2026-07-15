import QtQuick 2.15
import QtQuick.Controls 2.15
import QtQuick.Layouts 1.15
import SysMgr 1.0

Rectangle {
    property var serviceModel: null
    property var dbus: null
    property var tx: null

    color: "#f5f5f5"

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 16
        spacing: 8

        RowLayout {
            Layout.fillWidth: true

            Label {
                text: "Services"
                font.pixelSize: 22
                font.bold: true
            }

            Item { Layout.fillWidth: true }

            TextField {
                id: searchField
                placeholderText: "Filter services..."
                Layout.minimumWidth: 200
                onTextChanged: serviceModel.filterText = text
            }

            Button {
                text: "Refresh"
                onClicked: dbus.refreshServices()
            }
        }

        // Table header
        RowLayout {
            Layout.fillWidth: true
            Layout.leftMargin: 8
            spacing: 8

            Text { text: "Name"; width: 160; font.bold: true }
            Text { text: "Status"; width: 60; font.bold: true }
            Text { text: "Boot"; width: 60; font.bold: true }
            Text { text: "Description"; Layout.fillWidth: true; font.bold: true }
        }

        Rectangle {
            color: "#fff"
            Layout.fillWidth: true
            Layout.fillHeight: true

            ScrollView {
                anchors.fill: parent
                clip: true

                ListView {
                    id: serviceListView
                    model: serviceModel
                    spacing: 1

                    delegate: ServiceRow {
                        width: serviceListView.width
                        svcName: name
                        svcEnabled: enabled
                        svcRunning: running
                        svcMasked: masked
                        svcDescription: description

                        onStartRequested: runAction("start", name)
                        onStopRequested: runAction("stop", name)
                        onEnableRequested: runAction("enable", name)
                        onDisableRequested: runAction("disable", name)
                    }
                }
            }
        }
    }

    function runAction(type, name) {
        tx.begin()
        tx.addAction(type, name)
        tx.preview()
    }
}
