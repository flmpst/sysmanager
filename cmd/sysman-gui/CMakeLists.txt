find_package(Qt6 REQUIRED COMPONENTS Core Qml Quick)

qt_add_executable(sysman-gui
    main.cpp
    app.qrc
)

target_include_directories(sysman-gui PRIVATE ${CMAKE_SOURCE_DIR}/libsysmgr/include)

target_link_libraries(sysman-gui PRIVATE
    libsysmgr
    Qt6::Core Qt6::Qml Qt6::Quick
)

# Export QML dir for import path at runtime
target_compile_definitions(sysman-gui PRIVATE
    LIBSYMGR_QML_DIR="${CMAKE_SOURCE_DIR}/libsysmgr/qml"
)

# Install
install(TARGETS sysman-gui RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
