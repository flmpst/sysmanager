import QtQuick 2.15
import QtQuick.Controls 2.15

Rectangle {
    id: root

    property string svcName: ""
    property bool svcEnabled: false
    property bool svcRunning: false
    property bool svcMasked: false
    property string svcDescription: ""

    signal startRequested(string name)
    signal stopRequested(string name)
    signal enableRequested(string name)
    signal disableRequested(string name)

    height: 40
    color: mouseArea.containsMouse ? "#f0f0f0" : "transparent"

    Row {
        anchors.fill: parent
        anchors.leftMargin: 8
        spacing: 8

        // Status dot
        Rectangle {
            width: 10; height: 10
            radius: 5
            anchors.verticalCenter: parent.verticalCenter
            color: root.svcRunning ? "#27ae60" : (root.svcEnabled ? "#f39c12" : "#bdc3c7")
        }

        // Name
        Text {
            width: 160
            anchors.verticalCenter: parent.verticalCenter
            text: root.svcName
            font.bold: true
            elide: Text.ElideRight
        }

        // Status labels
        Text {
            width: 60
            anchors.verticalCenter: parent.verticalCenter
            text: root.svcRunning ? "● running" : "○ stopped"
            color: root.svcRunning ? "#27ae60" : "#999"
            font.pixelSize: 11
        }

        Text {
            width: 60
            anchors.verticalCenter: parent.verticalCenter
            text: root.svcMasked ? "masked" : (root.svcEnabled ? "enabled" : "disabled")
            color: root.svcMasked ? "#e74c3c" : (root.svcEnabled ? "#2980b9" : "#999")
            font.pixelSize: 11
        }

        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: root.svcDescription
            color: "#888"
            font.pixelSize: 11
            elide: Text.ElideRight
            width: parent.width - 380
        }

        // Action buttons
        Button {
            text: "▶"
            visible: !root.svcRunning && !root.svcMasked
            flat: true
            onClicked: root.startRequested(root.svcName)
        }
        Button {
            text: "■"
            visible: root.svcRunning && !root.svcMasked
            flat: true
            onClicked: root.stopRequested(root.svcName)
        }
        Button {
            text: root.svcEnabled ? "disable" : "enable"
            visible: !root.svcMasked
            flat: true
            onClicked: root.svcEnabled
                       ? root.disableRequested(root.svcName)
                       : root.enableRequested(root.svcName)
        }
    }

    MouseArea {
        id: mouseArea
        anchors.fill: parent
        hoverEnabled: true
    }
}
