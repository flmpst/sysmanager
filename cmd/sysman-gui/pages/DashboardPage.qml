import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import SysMgr 1.0

Rectangle {
    property var sysInfo: null
    property var dbus: null
    property bool rebootRequired: false
    property int offlineUpdateCount: 0
    property string diagSummary: ""
    signal requestRebootForUpdate()

    color: "#12141a"

    function runDoctor() {
        if (!dbus || !dbus.connected) return
        var raw = dbus.callMethod("Diagnose")
        if (!raw) {
            diagSummary = "未获取到诊断结果"
            return
        }
        try {
            var arr = JSON.parse(raw)
            if (!arr || arr.length === 0) {
                diagSummary = "✓ 所有模块自检通过"
            } else {
                var lines = []
                for (var i = 0; i < arr.length; i++) {
                    var p = arr[i]
                    lines.push("[" + (p.severity || "info") + "] " + p.module_id + ": " + p.title)
                }
                diagSummary = lines.join("\n")
            }
        } catch (e) {
            diagSummary = raw
        }
    }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 20
        spacing: 16

        RowLayout {
            Layout.fillWidth: true

            Label {
                text: "系统总览"
                color: "#eceff4"
                font.pixelSize: 22
                font.bold: true
            }

            Item { Layout.fillWidth: true }

            Button {
                text: "运行系统自检 (Doctor)"
                onClicked: runDoctor()
            }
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
        }

        Rectangle {
            visible: diagSummary !== ""
            Layout.fillWidth: true
            implicitHeight: diagLabel.implicitHeight + 24
            radius: 8
            color: "#1a1d26"
            border.color: "#2b3244"
            border.width: 1

            Label {
                id: diagLabel
                anchors.fill: parent
                anchors.margins: 12
                text: diagSummary
                color: "#d7dae0"
                font.family: "monospace"
                wrapMode: Text.WordWrap
            }
        }

        Item { Layout.fillHeight: true }
    }
}
