cmake_minimum_required(VERSION 3.16)
project(sysmanager VERSION 0.5 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_AUTOMOC ON)
set(CMAKE_AUTORCC ON)

add_subdirectory(libsysmgr)
add_subdirectory(cmd/sysman-gui)

option(BUILD_KCM "Build KDE Control Module (KF5)" OFF)
if(BUILD_KCM)
    add_subdirectory(kcm)
endif()
