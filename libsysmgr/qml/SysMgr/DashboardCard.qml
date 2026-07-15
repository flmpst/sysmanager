import QtQuick 2.15
import QtQuick.Controls 2.15

Rectangle {
    id: root

    property string cardIcon: ""
    property string cardLabel: ""
    property string cardValue: ""
    property string cardSub: ""
    property color cardColor: "#3498db"

    width: 200
    height: 120
    radius: 8
    color: Qt.lighter(cardColor, 1.5)
    border.color: cardColor
    border.width: 1

    Column {
        anchors.centerIn: parent
        spacing: 4

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            font.pixelSize: 28
            text: root.cardValue
            font.bold: true
            color: root.cardColor
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            font.pixelSize: 12
            text: root.cardLabel
            color: "#666"
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            font.pixelSize: 10
            text: root.cardSub
            color: "#999"
            visible: root.cardSub !== ""
        }
    }
}
