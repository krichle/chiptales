chiptales
=========

chiptales is an offline, read-only tool that decodes the data on chip cards,
mainly EMV payment cards, and explains every item in plain English.

Start
-----

- Start menu > chiptales opens a window with a chiptales> prompt. Type a
  command, for example "summary C:\path\card.xml" or "help"; "exit" closes
  the window.
- Drop a Cardpeek export (.xml) on chiptales.exe to see its summary.
- In any terminal, when chiptales is in PATH:

    chiptales readers
    chiptales read --summary
    chiptales summary C:\path\card.xml
    chiptales help

The user guide, chiptales-user-guide.pdf, is in this folder and in the
Start menu.

Files
-----

chiptales.exe              the program
chiptales-user-guide.pdf   user guide
LICENSE.txt                licence of the program (MIT License)
LICENSE-docs.txt           licence of the documentation (CC BY 4.0)
TRADEMARKS.txt             the chiptales name, logo and mark
THIRD_PARTY_NOTICES.txt    licences of the bundled libraries

Installed with the setup program, chiptales is removed in Settings > Apps >
Installed apps; the uninstall folder holds the uninstaller.

Suggestions and problems are welcome, every one is read and looked into:
https://github.com/krichle/chiptales/issues

Website: https://github.com/krichle/chiptales
Author:  Šimon Kotršál
