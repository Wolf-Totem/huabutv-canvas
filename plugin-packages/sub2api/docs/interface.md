# Sub2API 接口说明

- `sub2api-chat`：`POST /v1/chat/completions`，Bearer 鉴权，兼容 OpenAI 文本与 Agent 工具调用。
- `sub2api-responses`：`POST /v1/responses`，Bearer 鉴权，兼容 OpenAI Responses 与推理摘要。
- `sub2api-claude`：`POST /v1/messages`，Anthropic `x-api-key` 鉴权，支持原生 Claude 对话与工具调用。
- `sub2api-gemini`：`POST /v1beta/models/{{model}}:generateContent`，Google API Key 鉴权，支持原生多模态内容与工具调用。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "sub2api",
  "name": "Sub2API",
  "version": "1.0.0",
  "author": "Sub2API / 画布APP",
  "description": "Sub2API 统一网关官方协议插件，支持 OpenAI Chat Completions、OpenAI Responses、Anthropic Messages 与 Google Gemini 接口。",
  "permissions": [
    "generation.run",
    "media.read"
  ],
  "configuration": {
    "fields": [
      {
        "name": "apiKey",
        "type": "secret",
        "label": "API Key",
        "required": true
      }
    ]
  },
  "contributes": {
    "providers": [
      {
        "id": "sub2api-chat",
        "label": "Sub2API · OpenAI Chat",
        "capabilities": [
          "text"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "http://127.0.0.1:8080",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "上游模型 ID。"
          },
          {
            "name": "messages",
            "type": "message[]",
            "required": true,
            "mapping": "provider message container",
            "description": "包含历史消息和当前用户输入。"
          },
          {
            "name": "instructions",
            "type": "string",
            "required": false,
            "mapping": "system/instructions",
            "description": "系统指令。"
          },
          {
            "name": "temperature",
            "type": "number",
            "required": false,
            "mapping": "temperature",
            "description": "采样温度。"
          },
          {
            "name": "top_p",
            "type": "number",
            "required": false,
            "mapping": "top_p",
            "description": "核采样参数。"
          },
          {
            "name": "max_tokens",
            "type": "integer",
            "required": false,
            "mapping": "max_tokens/max_output_tokens",
            "description": "最大输出 token。"
          },
          {
            "name": "tools",
            "type": "array",
            "required": false,
            "mapping": "tools/toolConfig",
            "description": "工具定义。"
          },
          {
            "name": "tool_choice",
            "type": "object|string",
            "required": false,
            "mapping": "tool_choice",
            "description": "工具选择策略。"
          },
          {
            "name": "response_format",
            "type": "object",
            "required": false,
            "mapping": "response_format/text",
            "description": "结构化输出配置。"
          },
          {
            "name": "stream",
            "type": "boolean",
            "required": false,
            "mapping": "stream",
            "description": "流式开关；后台任务当前以最终响应归一。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/chat/completions",
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "messages": {
              "$ref": "request.messages"
            },
            "temperature": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.temperature"
              }
            },
            "top_p": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.top_p"
              }
            },
            "max_tokens": {
              "$omitEmpty": {
                "$coalesce": [
                  {
                    "$ref": "request.extra.max_tokens"
                  },
                  {
                    "$ref": "request.providerOptions.sub2api-chat.max_tokens"
                  }
                ]
              }
            },
            "tools": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.tools"
              }
            },
            "tool_choice": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.tool_choice"
              }
            },
            "response_format": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.response_format"
              }
            },
            "stream": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.stream"
              }
            },
            "stop": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.stop"
              }
            },
            "seed": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.seed"
              }
            },
            "frequency_penalty": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.frequency_penalty"
              }
            },
            "presence_penalty": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.presence_penalty"
              }
            },
            "logprobs": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.logprobs"
              }
            },
            "top_logprobs": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.top_logprobs"
              }
            },
            "user": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-chat.user"
              }
            }
          }
        },
        "agent": {
          "method": "POST",
          "path": "/v1/chat/completions",
          "contentType": "application/json",
          "body": {
            "$merge": [
              {
                "$ref": "request.extra.agent.chatCompletion"
              },
              {
                "model": {
                  "$ref": "request.model"
                }
              }
            ]
          }
        },
        "response": {
          "status": "succeeded",
          "textPaths": [
            "choices.0.message.content",
            "choices.0.text"
          ],
          "reasoningPaths": [
            "choices.0.message.reasoning_content"
          ],
          "usage": {
            "$ref": "response.usage"
          },
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message"
          ]
        },
        "agentResponse": {
          "textPaths": [
            "choices.0.message.content",
            "choices.0.text"
          ],
          "reasoningPaths": [
            "choices.0.message.reasoning_content"
          ],
          "toolCallsPath": "choices.0.message.tool_calls",
          "toolCallIdPaths": [
            "id"
          ],
          "toolCallNamePaths": [
            "function.name"
          ],
          "toolCallArgumentsPaths": [
            "function.arguments"
          ]
        }
      },
      {
        "id": "sub2api-responses",
        "label": "Sub2API · OpenAI Responses",
        "capabilities": [
          "text"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "http://127.0.0.1:8080",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "上游模型 ID。"
          },
          {
            "name": "messages",
            "type": "message[]",
            "required": true,
            "mapping": "provider message container",
            "description": "包含历史消息和当前用户输入。"
          },
          {
            "name": "instructions",
            "type": "string",
            "required": false,
            "mapping": "system/instructions",
            "description": "系统指令。"
          },
          {
            "name": "temperature",
            "type": "number",
            "required": false,
            "mapping": "temperature",
            "description": "采样温度。"
          },
          {
            "name": "top_p",
            "type": "number",
            "required": false,
            "mapping": "top_p",
            "description": "核采样参数。"
          },
          {
            "name": "max_tokens",
            "type": "integer",
            "required": false,
            "mapping": "max_tokens/max_output_tokens",
            "description": "最大输出 token。"
          },
          {
            "name": "tools",
            "type": "array",
            "required": false,
            "mapping": "tools/toolConfig",
            "description": "工具定义。"
          },
          {
            "name": "tool_choice",
            "type": "object|string",
            "required": false,
            "mapping": "tool_choice",
            "description": "工具选择策略。"
          },
          {
            "name": "response_format",
            "type": "object",
            "required": false,
            "mapping": "response_format/text",
            "description": "结构化输出配置。"
          },
          {
            "name": "stream",
            "type": "boolean",
            "required": false,
            "mapping": "stream",
            "description": "流式开关；后台任务当前以最终响应归一。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/responses",
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "input": {
              "$map": {
                "from": {
                  "$filter": {
                    "from": {
                      "$ref": "request.messages"
                    },
                    "as": "message",
                    "where": {
                      "$ne": [
                        {
                          "$ref": "message.role"
                        },
                        "system"
                      ]
                    }
                  }
                },
                "as": "message",
                "in": {
                  "$merge": [
                    {
                      "$ref": "message"
                    },
                    {
                      "content": {
                        "$if": {
                          "condition": {
                            "$ref": "message.content.0.type"
                          },
                          "then": {
                            "$map": {
                              "from": {
                                "$ref": "message.content"
                              },
                              "as": "part",
                              "in": {
                                "$switch": {
                                  "cases": [
                                    {
                                      "when": {
                                        "$eq": [
                                          {
                                            "$ref": "part.type"
                                          },
                                          "text"
                                        ]
                                      },
                                      "then": {
                                        "type": "input_text",
                                        "text": {
                                          "$ref": "part.text"
                                        }
                                      }
                                    },
                                    {
                                      "when": {
                                        "$eq": [
                                          {
                                            "$ref": "part.type"
                                          },
                                          "image_url"
                                        ]
                                      },
                                      "then": {
                                        "type": "input_image",
                                        "image_url": {
                                          "$ref": "part.image_url.url"
                                        }
                                      }
                                    }
                                  ],
                                  "default": {
                                    "$ref": "part"
                                  }
                                }
                              }
                            }
                          },
                          "else": {
                            "$ref": "message.content"
                          }
                        }
                      }
                    }
                  ]
                }
              }
            },
            "instructions": {
              "$omitEmpty": {
                "$ref": "request.instructions"
              }
            },
            "temperature": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.temperature"
              }
            },
            "top_p": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.top_p"
              }
            },
            "max_output_tokens": {
              "$omitEmpty": {
                "$coalesce": [
                  {
                    "$ref": "request.extra.max_output_tokens"
                  },
                  {
                    "$ref": "request.providerOptions.sub2api-responses.max_output_tokens"
                  }
                ]
              }
            },
            "tools": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.tools"
              }
            },
            "tool_choice": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.tool_choice"
              }
            },
            "text": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.text"
              }
            },
            "reasoning": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.reasoning"
              }
            },
            "previous_response_id": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.previous_response_id"
              }
            },
            "store": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.store"
              }
            },
            "metadata": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.metadata"
              }
            },
            "stream": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.stream"
              }
            },
            "truncation": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.truncation"
              }
            },
            "user": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-responses.user"
              }
            }
          }
        },
        "agent": {
          "method": "POST",
          "path": "/v1/responses",
          "contentType": "application/json",
          "body": {
            "$merge": [
              {
                "$ref": "request.extra.agent.responses"
              },
              {
                "model": {
                  "$ref": "request.model"
                }
              }
            ]
          }
        },
        "response": {
          "status": "succeeded",
          "textPaths": [
            "output_text"
          ],
          "reasoningPaths": [
            "reasoning.summary.0.text"
          ],
          "usage": {
            "$ref": "response.usage"
          },
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message"
          ]
        },
        "agentResponse": {
          "textPaths": [
            "output_text"
          ],
          "reasoningPaths": [
            "reasoning.summary.0.text"
          ],
          "toolCallsPath": "output",
          "toolCallIdPaths": [
            "call_id",
            "id"
          ],
          "toolCallNamePaths": [
            "name"
          ],
          "toolCallArgumentsPaths": [
            "arguments"
          ]
        }
      },
      {
        "id": "sub2api-claude",
        "label": "Sub2API · Anthropic Claude",
        "capabilities": [
          "text"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "http://127.0.0.1:8080",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "anthropic",
          "field": "apiKey"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "上游模型 ID。"
          },
          {
            "name": "messages",
            "type": "message[]",
            "required": true,
            "mapping": "provider message container",
            "description": "包含历史消息和当前用户输入。"
          },
          {
            "name": "instructions",
            "type": "string",
            "required": false,
            "mapping": "system/instructions",
            "description": "系统指令。"
          },
          {
            "name": "temperature",
            "type": "number",
            "required": false,
            "mapping": "temperature",
            "description": "采样温度。"
          },
          {
            "name": "top_p",
            "type": "number",
            "required": false,
            "mapping": "top_p",
            "description": "核采样参数。"
          },
          {
            "name": "max_tokens",
            "type": "integer",
            "required": false,
            "mapping": "max_tokens/max_output_tokens",
            "description": "最大输出 token。"
          },
          {
            "name": "tools",
            "type": "array",
            "required": false,
            "mapping": "tools/toolConfig",
            "description": "工具定义。"
          },
          {
            "name": "tool_choice",
            "type": "object|string",
            "required": false,
            "mapping": "tool_choice",
            "description": "工具选择策略。"
          },
          {
            "name": "response_format",
            "type": "object",
            "required": false,
            "mapping": "response_format/text",
            "description": "结构化输出配置。"
          },
          {
            "name": "stream",
            "type": "boolean",
            "required": false,
            "mapping": "stream",
            "description": "流式开关；后台任务当前以最终响应归一。"
          }
        ],
        "validations": [
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$and": [
                          {
                            "$not": {
                              "$ref": "part.valid"
                            }
                          },
                          {
                            "$not": {
                              "$in": [
                                {
                                  "$ref": "part.type"
                                },
                                [
                                  "document",
                                  "tool_use",
                                  "tool_result",
                                  "thinking",
                                  "redacted_thinking"
                                ]
                              ]
                            }
                          }
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Invalid Claude text/image input; native document, thinking and tool blocks must use the Anthropic schema."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$in": [
                          {
                            "$ref": "part.type"
                          },
                          [
                            "video",
                            "audio"
                          ]
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "This Messages profile does not encode audio or video content."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$and": [
                          {
                            "$eq": [
                              {
                                "$ref": "part.type"
                              },
                              "image"
                            ]
                          },
                          {
                            "$not": {
                              "$ref": "part.isInline"
                            }
                          },
                          {
                            "$not": {
                              "$in": [
                                {
                                  "$first": {
                                    "$split": [
                                      {
                                        "$ref": "part.value"
                                      },
                                      ":"
                                    ]
                                  }
                                },
                                [
                                  "http",
                                  "https"
                                ]
                              ]
                            }
                          }
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Claude remote images require an HTTP or HTTPS URL."
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/messages",
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "max_tokens": {
              "$coalesce": [
                {
                  "$ref": "request.extra.max_tokens"
                },
                {
                  "$ref": "request.providerOptions.sub2api-claude.max_tokens"
                },
                {
                  "$ref": "request.providerOptions.sub2api-claude.max_output_tokens"
                },
                4096
              ]
            },
            "system": {
              "$omitEmpty": {
                "$coalesce": [
                  {
                    "$ref": "request.instructions"
                  },
                  {
                    "$ref": "request.providerOptions.sub2api-claude.system"
                  },
                  {
                    "$map": {
                      "from": {
                        "$filter": {
                          "from": {
                            "$ref": "request.textMessages"
                          },
                          "as": "message",
                          "where": {
                            "$eq": [
                              {
                                "$ref": "message.role"
                              },
                              "system"
                            ]
                          }
                        }
                      },
                      "as": "message",
                      "in": {
                        "type": "text",
                        "text": {
                          "$ref": "message.text"
                        }
                      }
                    }
                  }
                ]
              }
            },
            "messages": {
              "$map": {
                "from": {
                  "$filter": {
                    "from": {
                      "$ref": "request.textMessages"
                    },
                    "as": "message",
                    "where": {
                      "$ne": [
                        {
                          "$ref": "message.role"
                        },
                        "system"
                      ]
                    }
                  }
                },
                "as": "message",
                "in": {
                  "role": {
                    "$ref": "message.role"
                  },
                  "content": {
                    "$map": {
                      "from": {
                        "$ref": "message.parts"
                      },
                      "as": "part",
                      "in": {
                        "$switch": {
                          "cases": [
                            {
                              "when": {
                                "$eq": [
                                  {
                                    "$ref": "part.type"
                                  },
                                  "text"
                                ]
                              },
                              "then": {
                                "$merge": [
                                  {
                                    "$ref": "part.raw"
                                  },
                                  {
                                    "type": "text",
                                    "text": {
                                      "$ref": "part.text"
                                    }
                                  }
                                ]
                              }
                            },
                            {
                              "when": {
                                "$eq": [
                                  {
                                    "$ref": "part.type"
                                  },
                                  "image"
                                ]
                              },
                              "then": {
                                "type": "image",
                                "cache_control": {
                                  "$omitEmpty": {
                                    "$ref": "part.raw.cache_control"
                                  }
                                },
                                "source": {
                                  "$if": {
                                    "condition": {
                                      "$ref": "part.isInline"
                                    },
                                    "then": {
                                      "type": "base64",
                                      "media_type": {
                                        "$ref": "part.mimeType"
                                      },
                                      "data": {
                                        "$ref": "part.data"
                                      }
                                    },
                                    "else": {
                                      "type": "url",
                                      "url": {
                                        "$ref": "part.value"
                                      }
                                    }
                                  }
                                }
                              }
                            }
                          ],
                          "default": {
                            "$ref": "part.raw"
                          }
                        }
                      }
                    }
                  }
                }
              }
            },
            "temperature": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.temperature"
              }
            },
            "top_p": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.top_p"
              }
            },
            "top_k": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.top_k"
              }
            },
            "stop_sequences": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.stop_sequences"
              }
            },
            "tools": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.tools"
              }
            },
            "tool_choice": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.tool_choice"
              }
            },
            "metadata": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.metadata"
              }
            },
            "stream": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.stream"
              }
            },
            "thinking": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.thinking"
              }
            },
            "service_tier": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.service_tier"
              }
            }
          },
          "headers": {
            "anthropic-version": {
              "$coalesce": [
                {
                  "$ref": "request.providerOptions.sub2api-claude.anthropic-version"
                },
                "2023-06-01"
              ]
            },
            "anthropic-beta": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-claude.anthropic-beta"
              }
            }
          }
        },
        "agent": {
          "method": "POST",
          "path": "/v1/messages",
          "contentType": "application/json",
          "body": {
            "$merge": [
              {
                "$ref": "request.extra.agent.claude"
              },
              {
                "model": {
                  "$ref": "request.model"
                }
              }
            ]
          },
          "headers": {
            "anthropic-version": "2023-06-01"
          }
        },
        "response": {
          "status": "succeeded",
          "text": {
            "$map": {
              "from": {
                "$filter": {
                  "from": {
                    "$ref": "response.content"
                  },
                  "as": "part",
                  "where": {
                    "$eq": [
                      {
                        "$ref": "part.type"
                      },
                      "text"
                    ]
                  }
                }
              },
              "as": "part",
              "in": {
                "$ref": "part.text"
              }
            }
          },
          "reasoning": {
            "$map": {
              "from": {
                "$filter": {
                  "from": {
                    "$ref": "response.content"
                  },
                  "as": "part",
                  "where": {
                    "$eq": [
                      {
                        "$ref": "part.type"
                      },
                      "thinking"
                    ]
                  }
                }
              },
              "as": "part",
              "in": {
                "$ref": "part.thinking"
              }
            }
          },
          "usage": {
            "$ref": "response.usage"
          },
          "errorPaths": [
            "error.type"
          ],
          "messagePaths": [
            "error.message"
          ]
        },
        "agentResponse": {
          "textPaths": [
            "content.0.text"
          ],
          "reasoningPaths": [
            "content.0.thinking"
          ],
          "toolCallsPath": "content",
          "toolCallIdPaths": [
            "id"
          ],
          "toolCallNamePaths": [
            "name"
          ],
          "toolCallArgumentsPaths": [
            "input"
          ]
        }
      },
      {
        "id": "sub2api-gemini",
        "label": "Sub2API · Google Gemini",
        "capabilities": [
          "text"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "http://127.0.0.1:8080",
        "requiresPublicMediaUrls": false,
        "auth": {
          "type": "google-api-key",
          "field": "apiKey"
        },
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "上游模型 ID。"
          },
          {
            "name": "messages",
            "type": "message[]",
            "required": true,
            "mapping": "provider message container",
            "description": "包含历史消息和当前用户输入。"
          },
          {
            "name": "instructions",
            "type": "string",
            "required": false,
            "mapping": "system/instructions",
            "description": "系统指令。"
          },
          {
            "name": "temperature",
            "type": "number",
            "required": false,
            "mapping": "temperature",
            "description": "采样温度。"
          },
          {
            "name": "top_p",
            "type": "number",
            "required": false,
            "mapping": "top_p",
            "description": "核采样参数。"
          },
          {
            "name": "max_tokens",
            "type": "integer",
            "required": false,
            "mapping": "max_tokens/max_output_tokens",
            "description": "最大输出 token。"
          },
          {
            "name": "tools",
            "type": "array",
            "required": false,
            "mapping": "tools/toolConfig",
            "description": "工具定义。"
          },
          {
            "name": "tool_choice",
            "type": "object|string",
            "required": false,
            "mapping": "tool_choice",
            "description": "工具选择策略。"
          },
          {
            "name": "response_format",
            "type": "object",
            "required": false,
            "mapping": "response_format/text",
            "description": "结构化输出配置。"
          },
          {
            "name": "stream",
            "type": "boolean",
            "required": false,
            "mapping": "stream",
            "description": "流式开关；后台任务当前以最终响应归一。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1beta/models/{{model}}:generateContent",
          "contentType": "application/json",
          "body": {
            "contents": {
              "$map": {
                "from": {
                  "$filter": {
                    "from": {
                      "$ref": "request.textMessages"
                    },
                    "as": "message",
                    "where": {
                      "$ne": [
                        {
                          "$ref": "message.role"
                        },
                        "system"
                      ]
                    }
                  }
                },
                "as": "message",
                "in": {
                  "role": {
                    "$if": {
                      "condition": {
                        "$eq": [
                          {
                            "$ref": "message.role"
                          },
                          "assistant"
                        ]
                      },
                      "then": "model",
                      "else": "user"
                    }
                  },
                  "parts": {
                    "$map": {
                      "from": {
                        "$ref": "message.parts"
                      },
                      "as": "part",
                      "in": {
                        "$if": {
                          "condition": {
                            "$eq": [
                              {
                                "$ref": "part.type"
                              },
                              "text"
                            ]
                          },
                          "then": {
                            "text": {
                              "$ref": "part.text"
                            }
                          },
                          "else": {
                            "$if": {
                              "condition": {
                                "$ref": "part.isInline"
                              },
                              "then": {
                                "inlineData": {
                                  "mimeType": {
                                    "$ref": "part.mimeType"
                                  },
                                  "data": {
                                    "$ref": "part.data"
                                  }
                                }
                              },
                              "else": {
                                "fileData": {
                                  "mimeType": {
                                    "$ref": "part.mimeType"
                                  },
                                  "fileUri": {
                                    "$ref": "part.value"
                                  }
                                }
                              }
                            }
                          }
                        }
                      }
                    }
                  }
                }
              }
            },
            "systemInstruction": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$ref": "request.instructions"
                  },
                  "then": {
                    "parts": [
                      {
                        "text": {
                          "$ref": "request.instructions"
                        }
                      }
                    ]
                  },
                  "else": {
                    "$if": {
                      "condition": {
                        "$gt": [
                          {
                            "$len": {
                              "$filter": {
                                "from": {
                                  "$ref": "request.textMessages"
                                },
                                "as": "message",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "message.role"
                                    },
                                    "system"
                                  ]
                                }
                              }
                            }
                          },
                          0
                        ]
                      },
                      "then": {
                        "parts": {
                          "$map": {
                            "from": {
                              "$filter": {
                                "from": {
                                  "$ref": "request.textMessages"
                                },
                                "as": "message",
                                "where": {
                                  "$eq": [
                                    {
                                      "$ref": "message.role"
                                    },
                                    "system"
                                  ]
                                }
                              }
                            },
                            "as": "system",
                            "in": {
                              "text": {
                                "$ref": "system.text"
                              }
                            }
                          }
                        }
                      },
                      "else": null
                    }
                  }
                }
              }
            },
            "generationConfig": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-gemini.generationConfig"
              }
            },
            "safetySettings": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-gemini.safetySettings"
              }
            },
            "tools": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-gemini.tools"
              }
            },
            "toolConfig": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-gemini.toolConfig"
              }
            },
            "cachedContent": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.sub2api-gemini.cachedContent"
              }
            }
          }
        },
        "agent": {
          "method": "POST",
          "path": "/v1beta/models/{{model}}:generateContent",
          "contentType": "application/json",
          "body": {
            "$ref": "request.extra.agent.gemini"
          }
        },
        "response": {
          "status": "succeeded",
          "text": {
            "$map": {
              "from": {
                "$filter": {
                  "from": {
                    "$ref": "response.candidates.0.content.parts"
                  },
                  "as": "part",
                  "where": {
                    "$ne": [
                      {
                        "$ref": "part.thought"
                      },
                      true
                    ]
                  }
                }
              },
              "as": "part",
              "in": {
                "$omitEmpty": {
                  "$ref": "part.text"
                }
              }
            }
          },
          "reasoning": {
            "$map": {
              "from": {
                "$filter": {
                  "from": {
                    "$ref": "response.candidates.0.content.parts"
                  },
                  "as": "part",
                  "where": {
                    "$eq": [
                      {
                        "$ref": "part.thought"
                      },
                      true
                    ]
                  }
                }
              },
              "as": "part",
              "in": {
                "$omitEmpty": {
                  "$ref": "part.text"
                }
              }
            }
          },
          "usage": {
            "$ref": "response.usageMetadata"
          },
          "errorPaths": [
            "error.code"
          ],
          "messagePaths": [
            "error.message"
          ]
        },
        "agentResponse": {
          "textPaths": [
            "candidates.0.content.parts.0.text"
          ],
          "toolCallsPath": "candidates.0.content.parts",
          "toolCallIdPaths": [
            "functionCall.id"
          ],
          "toolCallNamePaths": [
            "functionCall.name"
          ],
          "toolCallArgumentsPaths": [
            "functionCall.args"
          ],
          "toolCallThoughtSignaturePaths": [
            "thoughtSignature",
            "thought_signature"
          ]
        },
        "validations": [
          {
            "assert": {
              "$eq": [
                {
                  "$ref": "request.textInput.invalidCount"
                },
                0
              ]
            },
            "message": "Invalid text multimodal input; check media data and MIME type."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$not": {
                          "$in": [
                            {
                              "$ref": "part.type"
                            },
                            [
                              "text",
                              "image",
                              "video",
                              "audio"
                            ]
                          ]
                        }
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Unsupported media type for this native text profile."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textMessages"
                      },
                      "as": "message",
                      "where": {
                        "$not": {
                          "$in": [
                            {
                              "$ref": "message.role"
                            },
                            [
                              "system",
                              "user",
                              "assistant"
                            ]
                          ]
                        }
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Unsupported message role; use the native Agent path for tool conversations."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$filter": {
                          "from": {
                            "$ref": "request.textMessages"
                          },
                          "as": "message",
                          "where": {
                            "$eq": [
                              {
                                "$ref": "message.role"
                              },
                              "system"
                            ]
                          }
                        }
                      },
                      "as": "system",
                      "where": {
                        "$gt": [
                          {
                            "$len": {
                              "$filter": {
                                "from": {
                                  "$ref": "system.parts"
                                },
                                "as": "part",
                                "where": {
                                  "$ne": [
                                    {
                                      "$ref": "part.type"
                                    },
                                    "text"
                                  ]
                                }
                              }
                            }
                          },
                          0
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "System instructions accept text only."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$and": [
                          {
                            "$ne": [
                              {
                                "$ref": "part.type"
                              },
                              "text"
                            ]
                          },
                          {
                            "$not": {
                              "$ref": "part.isInline"
                            }
                          },
                          {
                            "$not": {
                              "$in": [
                                {
                                  "$first": {
                                    "$split": [
                                      {
                                        "$ref": "part.value"
                                      },
                                      ":"
                                    ]
                                  }
                                },
                                [
                                  "https"
                                ]
                              ]
                            }
                          }
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Unsupported media URI scheme for this native Gemini profile."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$and": [
                          {
                            "$ne": [
                              {
                                "$ref": "part.type"
                              },
                              "text"
                            ]
                          },
                          {
                            "$not": {
                              "$ref": "part.mimeType"
                            }
                          }
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Gemini media requires an explicit MIME type; provide media metadata."
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.textInput.parts"
                      },
                      "as": "part",
                      "where": {
                        "$and": [
                          {
                            "$ne": [
                              {
                                "$ref": "part.type"
                              },
                              "text"
                            ]
                          },
                          {
                            "$ne": [
                              {
                                "$first": {
                                  "$split": [
                                    {
                                      "$ref": "part.mimeType"
                                    },
                                    "/"
                                  ]
                                }
                              },
                              {
                                "$ref": "part.type"
                              }
                            ]
                          }
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "Media MIME type must match the declared image, video or audio content type."
          }
        ]
      }
    ]
  },
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>"
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
