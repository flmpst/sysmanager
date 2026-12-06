import QtQuick 2.15
import QtQuick.Controls 2.15
import QtQuick.Layouts 1.15
import SysMgr 1.0

Rectangle {
    property var sysInfo: null
    property bool rebootRequired: false
    property int offlineUpdateCount: 0
    signal requestRebootForUpdate()

    color: "#12141a"

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 20
        spacing: 16

        Label {
            text: "系统总览"
            color: "#eceff4"
            font.pixelSize: 22
            font.bold: true
        }

        // FMPM v2 @sre Offline Update / Reboot Status Banner
        Rectangle {
            visible: offlineUpdateCount > 0 || rebootRequired
            Layout.fillWidth: true
            implicitHeight: bannerRow.implicitHeight + 20
            radius: 10
            color: offlineUpdateCount > 0 ? "#1f3a2e" : "#3a2f1c"
            border.color: offlineUpdateCount > 0 ? "#2ecc71" : "#f39c12"
            border.width: 1

            RowLayout {
                id: bannerRow
                anchors.fill: parent
                anchors.margins: 12
                spacing: 12

                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 2

                    Label {
                        text: offlineUpdateCount > 0
                            ? ("已就绪 " + offlineUpdateCount + " 个 @sre 离线安全更新")
                            : "底层系统组件已更新，建议重启系统"
                        color: "#eceff4"
                        font.bold: true
                        font.pixelSize: 14
                    }
                    Label {
                        text: offlineUpdateCount > 0
                            ? "重启后将自动创建 Btrfs 快照并在安全恢复环境中应用更新"
                            : "检测到 /run/fmpm/reboot-required，重启后新内核或系统库将生效"
                        color: "#b8c0cc"
                        font.pixelSize: 12
                        wrapMode: Text.WordWrap
                    }
                }

                Button {
                    text: offlineUpdateCount > 0 ? "重启并安全更新" : "立即重启"
                    onClicked: requestRebootForUpdate()
                }
            }
        }

        GridLayout {
            columns: 3
            columnSpacing: 16
            rowSpacing: 16
            Layout.fillWidth: true

            DashboardCard {
                cardLabel: "主机名"
                cardValue: sysInfo ? sysInfo.hostname : "—"
                cardColor: "#3498db"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "内核版本"
                cardValue: sysInfo ? sysInfo.kernel : "—"
                cardColor: "#2ecc71"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "操作系统"
                cardValue: sysInfo ? sysInfo.os : "—"
                cardColor: "#9b59b6"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "处理器"
                cardValue: sysInfo ? sysInfo.cpuModel : "—"
                cardSub: sysInfo ? (sysInfo.cpuCores + " 核心 / " + sysInfo.cpuThreads + " 线程") : ""
                cardColor: "#e67e22"
                Layout.fillWidth: true
            }

            DashboardCard {
                cardLabel: "内存使用"
                cardValue: sysInfo ? Math.round(sysInfo.memoryUsage) + "%" : "—"
                cardSub: sysInfo ? ("可用 " + Math.round(sysInfo.memoryAvailKB / 1024) + " MB") : ""
                cardColor: "#e74c3c"
                Layout.fillWidth: true
            }

            Item { Layout.fillWidth: true; Layout.fillHeight: true }
        }
    }
}
