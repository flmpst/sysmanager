# Requires KF6 KCMUtils — not available on this system.
# Build with: cmake -DBUILD_KCM=ON ..
# Requires KF6 and KCMUtils development packages.

find_package(Qt6 REQUIRED COMPONENTS Core Qml Quick)
find_package(KF6 REQUIRED COMPONENTS KCMUtils)

qt_add_executable(kcm_sysmanager
    kcm_sysmanager.cpp
)

target_link_libraries(kcm_sysmanager PRIVATE
    libsysmgr
    Qt6::Core Qt6::Qml Qt6::Quick
    KF6::KCMUtils
)

install(TARGETS kcm_sysmanager
    DESTINATION ${CMAKE_INSTALL_LIBDIR}/kf6/kcm)
install(FILES kcm_sysmanager.desktop
    DESTINATION ${CMAKE_INSTALL_DATADIR}/kf6/kcm)
install(FILES kcm_sysmanager.json
    DESTINATION ${CMAKE_INSTALL_DATADIR}/kf6/kcm)
