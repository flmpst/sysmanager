# KDE Control Module for SysManager (KF6 + Qt6 Widgets)

cmake_minimum_required(VERSION 3.16)
project(sysmanager-kcm LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)
set(CMAKE_AUTORCC ON)

find_package(Qt6 REQUIRED COMPONENTS Core Widgets DBus)
find_package(KF6 REQUIRED COMPONENTS KCMUtils CoreAddons I18n ConfigWidgets)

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
target_link_libraries(kcm_sysmanager PRIVATE
    Qt6::Core Qt6::Widgets Qt6::DBus
    KF6::KCMUtils KF6::CoreAddons KF6::I18n KF6::ConfigWidgets
)

set(KCM_INSTALL_DIR "${CMAKE_INSTALL_LIBDIR}/qt6/plugins/plasma/kcms/systemsettings_qwidgets")
install(TARGETS kcm_sysmanager LIBRARY DESTINATION ${KCM_INSTALL_DIR})
install(FILES kcm_sysmanager.desktop DESTINATION ${CMAKE_INSTALL_DATADIR}/applications)
