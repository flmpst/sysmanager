import QtQuick
import QtQuick.Controls

ScrollView {
    id: root

    property string diffText: ""
    clip: true

    function parseAndRender(json) {
        diffText = json
        listView.model = 0
        try {
            var data = JSON.parse(json)
            var entries = data.entries || []
            listView.entries = entries
            listView.model = entries.length
            listView.visible = entries.length > 0
        } catch (e) {
            listView.entries = []
            listView.model = 0
            listView.visible = false
        }
    }

    ListView {
        id: listView
        property var entries: []
        anchors.fill: parent

        delegate: Column {
            required property int index
            width: listView.width
            spacing: 2
            padding: 4

            Text {
                text: {
                    var e = listView.entries[index]
                    var icon = e.type === "added" ? "+ " : (e.type === "removed" ? "- " : "~ ")
                    return icon + (e.component === "configs" ? e.key : e.component + "/" + e.key)
                }
                font.bold: true
                color: {
                    var t = listView.entries[index].type
                    return t === "added" ? "#2ecc71" : (t === "removed" ? "#e74c3c" : "#5dade2")
                }
            }

            Repeater {
                model: {
                    var body = listView.entries[index].body || ""
                    return body.split("\n").filter(function(l) { return l !== "" })
                }

                Text {
                    required property string modelData
                    text: {
                        var line = modelData
                        if (line.charAt(0) === '+') return "+ " + line.substring(1)
                        if (line.charAt(0) === '-') return "- " + line.substring(1)
                        if (line.charAt(0) === '@') return line
                        return "  " + line
                    }
                    font.family: "monospace"
                    font.pixelSize: 12
                    color: {
                        var c = modelData.charAt(0)
                        return c === '+' ? "#2ecc71" : (c === '-' ? "#e74c3c" : (c === '@' ? "#bb8fce" : "#d0d7e2"))
                    }
                    leftPadding: 16
                }
            }
        }
    }

    Label {
        anchors.centerIn: parent
        text: "(no changes)"
        visible: !listView.visible
        color: "#8c96a8"
    }
}
