import QtQuick
import QtQuick.Controls

Rectangle {
    id: root

    property string cardIcon: ""
    property string cardLabel: ""
    property string cardValue: ""
    property string cardSub: ""
    property color cardColor: "#3498db"

    implicitWidth: 220
    implicitHeight: 116
    radius: 10
    color: "#1a1d26"
    border.color: cardColor
    border.width: 1

    Column {
        anchors.centerIn: parent
        width: parent.width - 24
        spacing: 4

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            elide: Text.ElideRight
            font.pixelSize: 20
            text: root.cardValue
            font.bold: true
            color: root.cardColor
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            font.pixelSize: 12
            text: root.cardLabel
            color: "#cfd6e3"
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            elide: Text.ElideRight
            font.pixelSize: 11
            text: root.cardSub
            color: "#8c96a8"
            visible: root.cardSub !== ""
        }
    }
}
