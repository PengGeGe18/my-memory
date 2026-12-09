编译
```
fyne package -os windows -release
fyne package -os darwin -release

# adb install myapp.apk
fyne package -os android -appID com.example.myapp -icon mobileIcon.png

# Xcode窗口->设备和模拟器,找到你的手机，将myapp.app图标拖到你的应用列表中。
# 要在模拟器上安装，可以使用以下命令行工具：
# xcrun simctl install booted myapp.app
fyne package -os ios -appID com.example.myapp -icon mobileIcon.png
```