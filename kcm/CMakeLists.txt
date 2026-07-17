# KDE Control Module for SysManager (KF5 + Qt5 Widgets)
# When KF6 is available on the target system, switch to
# KQuickConfigModule + QML for consistency with sysman-gui.

cmake_minimum_required(VERSION 3.16)
project(sysmanager-kcm LANGUAGES CXX)

set(CMAKE_AUTOMOC ON)
set(CMAKE_AUTORCC ON)

find_package(Qt5 REQUIRED COMPONENTS Core Widgets DBus)
find_package(KF5KCMUtils REQUIRED)
find_package(KF5CoreAddons REQUIRED)
find_package(KF5I18n REQUIRED)
find_package(KF5ConfigWidgets REQUIRED)

set(kcm_SRCS
    kcm_sysmanager.cpp
    servicepage.cpp
    historypage.cpp
    snapshotpage.cpp
)

set(kcm_HDRS
    kcm_sysmanager.h
    servicepage.h
    historypage.h
    snapshotpage.h
)

add_library(kcm_sysmanager MODULE ${kcm_SRCS} ${kcm_HDRS})
target_include_directories(kcm_sysmanager PRIVATE ${CMAKE_CURRENT_SOURCE_DIR})
target_link_libraries(kcm_sysmanager
    Qt5::Core Qt5::Widgets Qt5::DBus
    KF5::KCMUtils KF5::CoreAddons KF5::I18n KF5::ConfigWidgets
)

# Install
set(KCM_INSTALL_DIR lib/kf5/kcm)
install(TARGETS kcm_sysmanager LIBRARY DESTINATION ${CMAKE_INSTALL_PREFIX}/${KCM_INSTALL_DIR})
install(FILES kcm_sysmanager.desktop DESTINATION share/kf5/kcms)
install(FILES kcm_sysmanager.json DESTINATION share/kf5/kcms)
