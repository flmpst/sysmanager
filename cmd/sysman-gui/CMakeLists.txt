find_package(Qt6 REQUIRED COMPONENTS Core Qml Quick QuickControls2)

qt_add_executable(sysman-gui
    main.cpp
    app.qrc
)

target_include_directories(sysman-gui PRIVATE ${CMAKE_SOURCE_DIR}/libsysmgr/include)

target_link_libraries(sysman-gui PRIVATE
    libsysmgr
    Qt6::Core Qt6::Qml Qt6::Quick Qt6::QuickControls2
)

target_compile_definitions(sysman-gui PRIVATE
    LIBSYMGR_QML_DIR="${CMAKE_SOURCE_DIR}/libsysmgr/qml"
    LIBSYMGR_INSTALLED_QML_DIR="${CMAKE_INSTALL_FULL_DATADIR}/sysmanager/qml"
)

install(TARGETS sysman-gui RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
