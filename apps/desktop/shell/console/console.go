// Package console connects a window program to the console of the program that started it.
//
// A Windows build of a window is a window program: Windows opens no console for it, and it starts with no standard
// output and no standard error unless they were redirected. Started from a terminal, it would not print its flag
// errors, its version line or its log there.
package console
