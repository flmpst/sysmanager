import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Rectangle {
    id: root
    property var dbus: null
    signal showDiffRequested(string diffJson)
    signal statusMessage(string msg)

    color: "#12141a"

    function refresh() {
        txModel.clear()
        if (!dbus || !dbus.connected) return
        var raw = dbus.callMethod("History")
        if (!raw) return
        try {
            var txs = JSON.parse(raw)
            for (var i = 0; i < txs.length; i++) {
                var t = txs[i]
                var acts = t.actions || []
                var summary = acts.length > 0
                    ? (acts[0].type + " " + acts[0].target + (acts.length > 1 ? " (+" + (acts.length - 1) + ")" : ""))
                    : "(no actions)"
                txModel.append({
                    txId: t.id || "",
                    createdAt: (t.created_at || "").substring(0, 19).replace("T", " "),
                    status: t.status || "",
                    summary: summary,
                    reason: t.reason || ""
                })
            }
        } catch (e) {}
    }

    ListModel { id: txModel }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 20
        spacing: 12

        RowLayout {
            Layout.fillWidth: true
            Label {
                text: "事务审计与回滚"
                color: "#eceff4"
                font.pixelSize: 22
                font.bold: true
            }
            Item { Layout.fillWidth: true }
            Button {
                text: "刷新"
                onClicked: refresh()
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
                model: txModel
                spacing: 4

                delegate: Rectangle {
                    required property string txId
                    required property string createdAt
                    required property string status
                    required property string summary
                    required property string reason
                    width: ListView.view.width
                    height: 44
                    radius: 6
                    color: "#1c202c"

                    RowLayout {
                        anchors.fill: parent
                        anchors.leftMargin: 12
                        anchors.rightMargin: 12
                        spacing: 10

                        Label { text: txId; color: "#5dade2"; font.bold: true; Layout.preferredWidth: 165; elide: Text.ElideRight }
                        Label { text: createdAt; color: "#cfd6e3"; Layout.preferredWidth: 145 }
                        Label {
                            text: status
                            color: status === "committed" ? "#2ecc71" : (status === "failed" ? "#e74c3c" : "#f39c12")
                            Layout.preferredWidth: 85
                        }
                        Label { text: summary + (reason ? " — " + reason : ""); color: "#a7b1c2"; Layout.fillWidth: true; elide: Text.ElideRight }
                        Button {
                            text: "Diff"
                            onClicked: {
                                if (!dbus) return
                                var d = dbus.callMethodArgs("DiffTransaction", [txId])
                                if (d) showDiffRequested(d)
                            }
                        }
                        Button {
                            text: "回滚"
                            enabled: status === "committed"
                            onClicked: {
                                if (dbus && dbus.callVoid("Rollback", [txId])) {
                                    statusMessage("已回滚事务: " + txId)
                                    refresh()
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
