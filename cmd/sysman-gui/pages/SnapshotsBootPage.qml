import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Rectangle {
    id: root
    property var dbus: null
    signal statusMessage(string msg)

    color: "#12141a"

    function refresh() {
        snapModel.clear()
        bootModel.clear()
        if (!dbus || !dbus.connected) return

        var snapRaw = dbus.callMethod("ListSnapshots")
        if (snapRaw) {
            try {
                var snaps = JSON.parse(snapRaw)
                for (var i = 0; i < snaps.length; i++) {
                    snapModel.append({
                        snapId: snaps[i].id || "",
                        createdAt: (snaps[i].created_at || "").substring(0, 19).replace("T", " "),
                        description: snaps[i].description || ""
                    })
                }
            } catch (e) {}
        }

        var bootRaw = dbus.callMethod("BootList")
        if (bootRaw) {
            try {
                var entries = JSON.parse(bootRaw)
                for (var j = 0; j < entries.length; j++) {
                    bootModel.append({
                        entryId: entries[j].id || "",
                        title: entries[j].title || entries[j].id || "",
                        linuxPath: entries[j].linux || "",
                        isDefault: !!entries[j]["default"]
                    })
                }
            } catch (e) {}
        }
    }

    ListModel { id: snapModel }
    ListModel { id: bootModel }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 20
        spacing: 14

        RowLayout {
            Layout.fillWidth: true
            Label {
                text: "Btrfs 快照"
                color: "#eceff4"
                font.pixelSize: 20
                font.bold: true
            }
            Item { Layout.fillWidth: true }
            TextField {
                id: snapDescField
                placeholderText: "快照描述..."
                Layout.preferredWidth: 220
            }
            Button {
                text: "创建快照"
                onClicked: {
                    if (!dbus) return
                    var desc = snapDescField.text.trim() || "manual snapshot"
                    var id = dbus.callMethodArgs("CreateSnapshot", [desc])
                    if (id) {
                        statusMessage("已创建快照: " + id)
                        snapDescField.text = ""
                        refresh()
                    }
                }
            }
        }

        Rectangle {
            Layout.fillWidth: true
            Layout.fillHeight: true
            color: "#161922"
            border.color: "#252a38"
            border.width: 1
            radius: 8

            ListView {
                anchors.fill: parent
                anchors.margins: 6
                clip: true
                model: snapModel
                spacing: 4

                delegate: Rectangle {
                    required property string snapId
                    required property string createdAt
                    required property string description
                    width: ListView.view.width
                    height: 40
                    radius: 6
                    color: "#1c202c"

                    RowLayout {
                        anchors.fill: parent
                        anchors.leftMargin: 12
                        anchors.rightMargin: 12
                        spacing: 10

                        Label { text: snapId; color: "#5dade2"; font.bold: true; Layout.preferredWidth: 180; elide: Text.ElideRight }
                        Label { text: createdAt; color: "#cfd6e3"; Layout.preferredWidth: 150 }
                        Label { text: description; color: "#a7b1c2"; Layout.fillWidth: true; elide: Text.ElideRight }
                        Button {
                            text: "删除"
                            onClicked: {
                                if (dbus && dbus.callVoid("DeleteSnapshot", [snapId])) {
                                    statusMessage("已删除快照: " + snapId)
                                    refresh()
                                }
                            }
                        }
                    }
                }
            }
        }

        Label {
            text: "引导项 (systemd-boot)"
            color: "#eceff4"
            font.pixelSize: 20
            font.bold: true
        }

        Rectangle {
            Layout.fillWidth: true
            Layout.fillHeight: true
            color: "#161922"
            border.color: "#252a38"
            border.width: 1
            radius: 8

            ListView {
                anchors.fill: parent
                anchors.margins: 6
                clip: true
                model: bootModel
                spacing: 4

                delegate: Rectangle {
                    required property string entryId
                    required property string title
                    required property string linuxPath
                    required property bool isDefault
                    width: ListView.view.width
                    height: 40
                    radius: 6
                    color: "#1c202c"

                    RowLayout {
                        anchors.fill: parent
                        anchors.leftMargin: 12
                        anchors.rightMargin: 12
                        spacing: 10

                        Label {
                            text: isDefault ? "★" : " "
                            color: "#2ecc71"
                            Layout.preferredWidth: 20
                        }
                        Label { text: title; color: "#eceff4"; font.bold: true; Layout.preferredWidth: 220; elide: Text.ElideRight }
                        Label { text: entryId; color: "#8c96a8"; Layout.fillWidth: true; elide: Text.ElideRight }
                        Button {
                            text: "设为默认"
                            enabled: !isDefault
                            onClicked: {
                                if (dbus && dbus.callVoid("BootSetDefault", [entryId, false])) {
                                    statusMessage("已设置默认引导项: " + entryId)
                                    refresh()
                                }
                            }
                        }
                        Button {
                            text: "下次启动"
                            onClicked: {
                                if (dbus && dbus.callVoid("BootSetDefault", [entryId, true])) {
                                    statusMessage("已预约下次启动: " + entryId)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
