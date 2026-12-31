find_package(Qt6 REQUIRED COMPONENTS Core DBus Qml Quick)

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
    ARCHIVE DESTINATION ${CMAKE_INSTALL_LIBDIR}
    LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}
)
install(DIRECTORY include/libsysmgr
    DESTINATION ${CMAKE_INSTALL_INCLUDEDIR}
)
install(DIRECTORY qml/SysMgr
    DESTINATION ${CMAKE_INSTALL_DATADIR}/sysmanager/qml
)
