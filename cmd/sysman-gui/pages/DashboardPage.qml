import QtQuick 2.15
import QtQuick.Controls 2.15
import QtQuick.Layouts 1.15
import SysMgr 1.0

Rectangle {
    property var sysInfo: null

    color: "#f5f5f5"

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 16
        spacing: 16

        Label {
            text: "System Overview"
            font.pixelSize: 22
            font.bold: true
        }

        GridLayout {
            columns: 3
            columnSpacing: 16
            rowSpacing: 16
            Layout.fillWidth: true

            DashboardCard {
                cardLabel: "Hostname"
                cardValue: sysInfo ? sysInfo.hostname : "—"
                cardColor: "#3498db"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "Kernel"
                cardValue: sysInfo ? sysInfo.kernel : "—"
                cardColor: "#2ecc71"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "OS"
                cardValue: sysInfo ? sysInfo.os : "—"
                cardColor: "#9b59b6"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "CPU"
                cardValue: sysInfo ? sysInfo.cpuModel : "—"
                cardSub: sysInfo ? (sysInfo.cpuCores + " cores / " + sysInfo.cpuThreads + " threads") : ""
                cardColor: "#e67e22"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "Memory"
                cardValue: sysInfo ? Math.round(sysInfo.memoryUsage) + "%" : "—"
                cardSub: sysInfo ? Math.round(sysInfo.memoryAvailKB / 1024) + " MB free" : ""
                cardColor: "#e74c3c"
                Layout.fillWidth: true
            }

            Item { Layout.fillWidth: true; Layout.fillHeight: true }
        }
    }
}
