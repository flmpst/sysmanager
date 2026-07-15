# Work around broken QML plugin references in Ubuntu's Qt6 packages
# by finding modules individually.
find_package(Qt6Core REQUIRED)
find_package(Qt6DBus REQUIRED)

# Qt6Qml pulls in all QML plugin configs which reference missing .so files.
# Find Qml and Quick configs manually instead.
find_path(QT6_QML_CONFIG NAMES Qt6QmlConfig.cmake
    PATHS /usr/lib/x86_64-linux-gnu/cmake/Qt6Qml
    NO_DEFAULT_PATH)
find_path(QT6_QUICK_CONFIG NAMES Qt6QuickConfig.cmake
    PATHS /usr/lib/x86_64-linux-gnu/cmake/Qt6Quick
    NO_DEFAULT_PATH)

if(NOT QT6_QML_CONFIG OR NOT QT6_QUICK_CONFIG)
    message(FATAL_ERROR "Qt6Qml or Qt6Quick not found")
endif()

# Manually load only the config files we need, skipping QmlPlugins
macro(qt_load_config config_file)
    include(${config_file})
endmacro()

# Don't load Qt6QmlPlugins.cmake
set(__qt_internal_no_qml_plugins TRUE)
include(${QT6_QML_CONFIG}/Qt6QmlConfig.cmake)
include(${QT6_QUICK_CONFIG}/Qt6QuickConfig.cmake)
# Re-enable QML plugins for qt_add_qml_module etc.
unset(__qt_internal_no_qml_plugins)

add_library(libsysmgr STATIC
    src/dbusclient.cpp
    src/servicemodel.cpp
    src/systeminfo.cpp
    src/txhelper.cpp
    include/libsysmgr/dbusclient.h
    include/libsysmgr/servicemodel.h
    include/libsysmgr/systeminfo.h
    include/libsysmgr/txhelper.h
)

target_include_directories(libsysmgr PUBLIC include)
target_link_libraries(libsysmgr PUBLIC
    Qt6::Core Qt6::DBus Qt6::Qml Qt6::Quick
)

install(TARGETS libsysmgr
    LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}
)
install(DIRECTORY include/libsysmgr
    DESTINATION ${CMAKE_INSTALL_INCLUDEDIR}
)
