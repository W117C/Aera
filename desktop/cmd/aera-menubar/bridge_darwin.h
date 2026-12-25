#ifndef AERA_MENUBAR_BRIDGE_H
#define AERA_MENUBAR_BRIDGE_H

void aeraMenuRunLoop(int showMetrics);
void aeraMenuSetShowMetrics(int showMetrics);
void aeraMenuUpdateBarTitle(const char *titleUTF8);
void aeraMenuApplySnapshotJSON(const char *jsonUTF8);
void aeraMenuSetCaffeinateState(int active);

// Implemented in Go (//export)
extern void goOnPopoverVisibilityChanged(int open);
extern void goOnAction(char *actionUTF8);

#endif
