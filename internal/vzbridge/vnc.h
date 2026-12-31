#pragma once
#include <stdbool.h>
#include <stdint.h>

void *vmvz_newVNCServer(void *vmPtr, uint16_t port, const char *passwordUTF8, bool hasPassword);
uint16_t vmvz_vncServerPort(void *srvPtr);
void vmvz_stopVNCServer(void *srvPtr);
