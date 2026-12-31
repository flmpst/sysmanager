import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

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

    height: 42
    radius: 6
    color: hoverHandler.hovered ? "#222736" : "#181c24"

    HoverHandler {
        id: hoverHandler
    }

    RowLayout {
        anchors.fill: parent
        anchors.leftMargin: 12
        anchors.rightMargin: 12
        spacing: 10

        Rectangle {
            width: 10
            height: 10
            radius: 5
            color: root.svcRunning ? "#2ecc71" : (root.svcEnabled ? "#f39c12" : "#6c7689")
        }

        Label {
            Layout.preferredWidth: 190
            text: root.svcName
            color: "#eceff4"
            font.bold: true
            elide: Text.ElideRight
        }

        Label {
            Layout.preferredWidth: 84
            text: root.svcRunning ? "● running" : "○ stopped"
            color: root.svcRunning ? "#2ecc71" : "#8c96a8"
            font.pixelSize: 12
        }

        Label {
            Layout.preferredWidth: 74
            text: root.svcMasked ? "masked" : (root.svcEnabled ? "enabled" : "disabled")
            color: root.svcMasked ? "#e74c3c" : (root.svcEnabled ? "#5dade2" : "#8c96a8")
            font.pixelSize: 12
        }

        Label {
            Layout.fillWidth: true
            text: root.svcDescription
            color: "#a7b1c2"
            font.pixelSize: 12
            elide: Text.ElideRight
        }

        Button {
            text: root.svcEnabled ? "Disable" : "Enable"
            visible: !root.svcMasked
            onClicked: root.svcEnabled
                       ? root.disableRequested(root.svcName)
                       : root.enableRequested(root.svcName)
        }
    }
}
