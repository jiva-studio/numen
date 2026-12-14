// Package console connects a window program to the console of the program that started it.
//
// A Windows build of a window is a window program: Windows opens no console for it, and it starts with no standard
// output and no standard error unless they were redirected. Started from a terminal, its flags, its version line
// and its log would reach nobody.
package console
