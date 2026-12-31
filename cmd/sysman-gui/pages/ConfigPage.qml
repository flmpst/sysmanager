import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Rectangle {
    id: root
    property var dbus: null
    property var tx: null
    property var allTimezones: []

    color: "#12141a"

    function readFirstLine(path) {
        if (!dbus || !dbus.connected) return ""
        var raw = dbus.callMethodArgs("ReadConfig", [path])
        if (!raw) return ""
        return raw.trim().split("\n")[0].trim()
    }

    function refresh() {
        hostnameField.text = readFirstLine("/etc/hostname")
        if (allTimezones.length === 0 && dbus) {
            allTimezones = dbus.availableTimezones()
            timezoneCombo.model = allTimezones
        }
        var curTz = readFirstLine("/etc/timezone")
        var tzIdx = allTimezones.indexOf(curTz)
        if (tzIdx >= 0) timezoneCombo.currentIndex = tzIdx
        else timezoneCombo.editText = curTz
        localeField.text = readFirstLine("/etc/locale.conf")
        keymapField.text = readFirstLine("/etc/vconsole.conf")
    }

    function applySemantic(verb, target) {
        if (!tx || !target || target.trim() === "") return
        tx.begin()
        tx.addAction("semantic_config", target.trim(), JSON.stringify({ verb: verb }))
        tx.preview()
    }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 20
        spacing: 16

        Label {
            text: "系统设置 (事务语义配置)"
            color: "#eceff4"
            font.pixelSize: 22
            font.bold: true
        }

        Label {
            text: "所有配置变更均通过 sysmgr 事务预览 Diff 后再提交，可在“事务日志”中回滚。"
            color: "#8c96a8"
            font.pixelSize: 12
        }

        GridLayout {
            columns: 3
            columnSpacing: 12
            rowSpacing: 12
            Layout.fillWidth: true

            Label { text: "主机名 (Hostname)"; color: "#cfd6e3" }
            TextField { id: hostnameField; Layout.fillWidth: true; placeholderText: "flmplinux" }
            Button { text: "预览并应用"; onClicked: applySemantic("set_hostname", hostnameField.text) }

            Label { text: "时区 (Timezone)"; color: "#cfd6e3" }
            ComboBox {
                id: timezoneCombo
                Layout.fillWidth: true
                editable: true
                model: root.allTimezones
            }
            Button { text: "预览并应用"; onClicked: applySemantic("set_timezone", timezoneCombo.editText) }

            Label { text: "系统语言 (Locale)"; color: "#cfd6e3" }
            TextField { id: localeField; Layout.fillWidth: true; placeholderText: "en_US.UTF-8" }
            Button { text: "预览并应用"; onClicked: applySemantic("set_locale", localeField.text) }

            Label { text: "控制台键盘 (Keymap)"; color: "#cfd6e3" }
            TextField { id: keymapField; Layout.fillWidth: true; placeholderText: "us" }
            Button { text: "预览并应用"; onClicked: applySemantic("set_keymap", keymapField.text) }

            Label { text: "添加 DNS 服务器"; color: "#cfd6e3" }
            TextField { id: dnsField; Layout.fillWidth: true; placeholderText: "223.5.5.5" }
            Button { text: "添加 DNS"; onClicked: applySemantic("add_dns", dnsField.text) }
        }

        RowLayout {
            spacing: 12
            Label { text: "NTP 时间同步"; color: "#cfd6e3" }
            Button { text: "启用 NTP"; onClicked: applySemantic("set_ntp", "true") }
            Button { text: "禁用 NTP"; onClicked: applySemantic("set_ntp", "false") }
        }

        Item { Layout.fillHeight: true }
    }
}
