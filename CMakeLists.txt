cmake_minimum_required(VERSION 3.16)
project(sysmanager VERSION 0.6 LANGUAGES CXX)

include(GNUInstallDirs)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)
set(CMAKE_AUTORCC ON)

add_subdirectory(libsysmgr)
add_subdirectory(cmd/sysman-gui)

option(BUILD_SRE_GUI "Build the SRE recovery GUI (Qt6 Widgets, linuxfb)" ON)
if(BUILD_SRE_GUI)
    add_subdirectory(sre-gui)
endif()

option(BUILD_KCM "Build KDE Control Module (KF6 / Qt6 Widgets)" OFF)
if(BUILD_KCM)
    add_subdirectory(kcm)
endif()
