import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import SysMgr 1.0
import "pages"

ApplicationWindow {
    id: app
    title: "FlmpLinux SysManager Control Center"
    width: 1080
    height: 680
    minimumWidth: 840
    minimumHeight: 540
    visible: true
    color: "#12141a"

    readonly property var navItems: [
        { title: "系统总览", subtitle: "硬件与健康状态" },
        { title: "系统设置", subtitle: "主机名 / 时区 / DNS" },
        { title: "系统服务", subtitle: "systemd 单元管理" },
        { title: "快照与引导", subtitle: "Btrfs / systemd-boot" },
        { title: "事务日志", subtitle: "审计与回滚" }
    ]

    function refreshAll() {
        if (!dbus.connected) {
            dbus.connectToDaemon()
            return
        }
        dbus.refreshStatus()
        dbus.refreshServices()
        configPage.refresh()
        snapBootPage.refresh()
        historyPage.refresh()
    }

    DBusClient {
        id: dbus
        onErrorOccurred: (msg) => { statusText.text = "Error: " + msg }
        onConnectedChanged: {
            if (connected) {
                statusText.text = "已连接到 sysmgr (org.flmp.SysManager)"
                refreshAll()
            } else {
                statusText.text = "未连接到 sysmgr 守护进程"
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
        client: dbus
        onPreviewReady: (diff) => diffDialog.show(diff)
        onCommitted: {
            statusText.text = "事务已提交"
            refreshAll()
        }
        onCancelled: {
            statusText.text = "事务已取消"
        }
        onErrorChanged: {
            if (lastError !== "")
                statusText.text = "Error: " + lastError
        }
    }

    Component.onCompleted: dbus.connectToDaemon()

    Connections {
        target: dbus
        function onStatusReceived(json) { sysInfo.parse(json) }
        function onServicesReceived(json) { serviceModel.load(json) }
    }

    RowLayout {
        anchors.fill: parent
        spacing: 0

        // YaST2-style left navigation rail
        Rectangle {
            Layout.preferredWidth: 228
            Layout.fillHeight: true
            color: "#171a22"
            border.color: "#252a38"
            border.width: 1

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 12
                spacing: 8

                Label {
                    text: "SysManager"
                    color: "#eceff4"
                    font.pixelSize: 20
                    font.bold: true
                }

                Label {
                    text: "FlmpLinux 控制中心"
                    color: "#8c96a8"
                    font.pixelSize: 12
                    Layout.bottomMargin: 8
                }

                Repeater {
                    model: app.navItems

                    Rectangle {
                        required property int index
                        required property var modelData
                        Layout.fillWidth: true
                        height: 54
                        radius: 8
                        color: stack.currentIndex === index ? "#263854" : (itemHover.hovered ? "#1f2430" : "transparent")
                        border.color: stack.currentIndex === index ? "#3d6cb9" : "transparent"
                        border.width: 1

                        HoverHandler { id: itemHover }
                        TapHandler {
                            onTapped: {
                                stack.currentIndex = index
                                if (index === 1) configPage.refresh()
                                else if (index === 2) dbus.refreshServices()
                                else if (index === 3) snapBootPage.refresh()
                                else if (index === 4) historyPage.refresh()
                            }
                        }

                        ColumnLayout {
                            anchors.fill: parent
                            anchors.leftMargin: 12
                            anchors.rightMargin: 12
                            spacing: 2

                            Item { Layout.fillHeight: true }
                            Label {
                                text: modelData.title
                                color: stack.currentIndex === index ? "#ffffff" : "#d7dae0"
                                font.pixelSize: 14
                                font.bold: stack.currentIndex === index
                            }
                            Label {
                                text: modelData.subtitle
                                color: "#8c96a8"
                                font.pixelSize: 11
                            }
                            Item { Layout.fillHeight: true }
                        }
                    }
                }

                Item { Layout.fillHeight: true }

                Button {
                    Layout.fillWidth: true
                    text: "刷新全部"
                    onClicked: app.refreshAll()
                }
            }
        }

        // Right workspace StackLayout
        StackLayout {
            id: stack
            Layout.fillWidth: true
            Layout.fillHeight: true
            currentIndex: 0

            DashboardPage {
                id: dashPage
                sysInfo: sysInfo
                dbus: dbus
            }

            ConfigPage {
                id: configPage
                dbus: dbus
                tx: tx
            }

            ServicePage {
                id: servicePage
                serviceModel: serviceModel
                dbus: dbus
                tx: tx
            }

            SnapshotsBootPage {
                id: snapBootPage
                dbus: dbus
                onStatusMessage: (msg) => { statusText.text = msg }
            }

            HistoryPage {
                id: historyPage
                dbus: dbus
                onShowDiffRequested: (diffJson) => {
                    readOnlyDiffViewer.parseAndRender(diffJson)
                    readOnlyDiffDialog.open()
                }
                onStatusMessage: (msg) => { statusText.text = msg }
            }
        }
    }

    footer: Rectangle {
        height: 32
        color: "#151820"
        border.color: "#252a38"
        border.width: 1

        RowLayout {
            anchors.fill: parent
            anchors.leftMargin: 14
            anchors.rightMargin: 14

            Rectangle {
                width: 8
                height: 8
                radius: 4
                color: dbus.connected ? "#2ecc71" : "#e74c3c"
            }

            Label {
                id: statusText
                text: dbus.connected ? "Connected" : "Disconnected"
                color: "#cfd6e3"
                font.pixelSize: 12
                Layout.fillWidth: true
                elide: Text.ElideRight
            }
        }
    }

    // Transaction Preview Diff Dialog
    Dialog {
        id: diffDialog
        title: "预览事务变更"
        standardButtons: Dialog.Ok | Dialog.Cancel
        width: 660
        height: 440
        anchors.centerIn: parent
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

    // Read-only Historical Diff Dialog
    Dialog {
        id: readOnlyDiffDialog
        title: "历史事务差异"
        standardButtons: Dialog.Close
        width: 660
        height: 440
        anchors.centerIn: parent
        modal: true

        DiffViewer {
            id: readOnlyDiffViewer
            anchors.fill: parent
        }
    }
}
