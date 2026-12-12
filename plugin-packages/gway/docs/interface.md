# 请求与响应

- `gway-chat` 使用 Chat Completions（`/v1/chat/completions`），传入消息历史，读取回答、推理内容和 usage。流式对话由宿主的 Chat Completions SSE 处理器读取，Agent 工具调用使用同一协议。
- 创无界 Responses 协议（`gway-responses`）使用 OpenAI Responses 接口（`POST /v1/responses`），默认服务地址 `https://api.chuangwujie.com`，将非 system 消息映射为 `input`（`input_text`/`input_image`）、系统指令映射为 `instructions`，并支持 `reasoning`、`tools`、`previous_response_id`、Agent 工具调用与多模态输入。[创无界 Responses 介绍](https://docs.chuangwujie.com/openai/responses-intro)
- 创无界图片协议（`gway-image`）每个任务生成一张图片。文生图向 `/v1/images/generations` 提交 JSON，图生图向 `/v1/images/edits` 提交 JSON，按参考顺序填入 `images[].image_url`。两者的请求体均包含 `async: true`、`response_format: "url"` 和 `n: 1`。参考图使用公网 HTTPS 地址，传入单独的蒙版会收到明确提示。获取任务 ID 后在原创建路径追加 `/{id}` 查询，从 `data[].url` 读取图片。[图片参数说明](https://docs.chuangwujie.com/image-api/endpoints/validation-rules)
- 创无界视频协议（`gway-video`）通过 `POST /v1/videos` 创建生成任务。画布的时长转为正整数 `seconds`，画幅转为 `aspect_ratio`，清晰度转为小写 `resolution`。图片、视频、音频按各自的素材顺序放入 `references[]`，每项包含 `type`、`role`、`source`。普通参考的角色为 `reference`，支持首尾帧的模型可使用 `first_frame`、`last_frame`。仅在模型支持时使用续写和显式的 seed、fps、generate_audio、watermark 选项。[视频参数说明](https://docs.chuangwujie.com/video-api/integration/validation-rules)
- 视频生成按原任务 ID 查询 `GET /v1/videos/{id}`，完成时优先读取 `video_url` 并保留签名参数。完成状态暂缺结果地址时继续轮询，失败时读取 `error.message`。旧渠道已有的专用视频编辑操作（如局部重绘）沿用 `/v1/video/edits` 的独立映射，只适用于明确提供该接口的渠道。[查询任务与获取视频](https://docs.chuangwujie.com/video-api/integration/query-results)

直连创无界时，创建与查询使用同一服务地址 `https://api.chuangwujie.com` 和同一 API Key。[创无界 Responses](https://docs.chuangwujie.com/openai/responses-intro) · [创无界图片快速开始](https://docs.chuangwujie.com/image-api/endpoints/quickstart) · [创无界视频快速开始](https://docs.chuangwujie.com/video-api/integration/quickstart)。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "gway",
  "name": "新极途",
  "version": "1.2.0",
  "author": "画布 APP",
  "description": "提供新极途文本协议、创无界 Responses LLM 协议、创无界图片协议和创无界视频协议。",
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>",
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
        "id": "gway-chat",
        "label": "新极途 · 文本",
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
        "baseUrl": "https://ai.gway.dev",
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
                "$ref": "request.providerOptions.gway-chat.temperature"
              }
            },
            "top_p": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.top_p"
              }
            },
            "max_tokens": {
              "$omitEmpty": {
                "$coalesce": [
                  {
                    "$ref": "request.extra.max_tokens"
                  },
                  {
                    "$ref": "request.providerOptions.gway-chat.max_tokens"
                  }
                ]
              }
            },
            "tools": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.tools"
              }
            },
            "tool_choice": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.tool_choice"
              }
            },
            "response_format": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.response_format"
              }
            },
            "stream": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.stream"
              }
            },
            "stop": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.stop"
              }
            },
            "seed": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.seed"
              }
            },
            "frequency_penalty": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.frequency_penalty"
              }
            },
            "presence_penalty": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.presence_penalty"
              }
            },
            "logprobs": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.logprobs"
              }
            },
            "top_logprobs": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.top_logprobs"
              }
            },
            "user": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-chat.user"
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
        "id": "gway-responses",
        "label": "创无界 · Responses",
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
        "baseUrl": "https://api.chuangwujie.com",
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
            "mapping": "input",
            "description": "过滤 system 消息；文本块转为 input_text，图片块转为 input_image。"
          },
          {
            "name": "instructions",
            "type": "string",
            "required": false,
            "mapping": "instructions",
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
            "mapping": "max_output_tokens",
            "description": "最大输出 token。"
          },
          {
            "name": "tools",
            "type": "array",
            "required": false,
            "mapping": "tools",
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
            "mapping": "text",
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
                "$ref": "request.providerOptions.gway-responses.temperature"
              }
            },
            "top_p": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.top_p"
              }
            },
            "max_output_tokens": {
              "$omitEmpty": {
                "$coalesce": [
                  {
                    "$ref": "request.extra.max_output_tokens"
                  },
                  {
                    "$ref": "request.providerOptions.gway-responses.max_output_tokens"
                  }
                ]
              }
            },
            "tools": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.tools"
              }
            },
            "tool_choice": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.tool_choice"
              }
            },
            "text": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.text"
              }
            },
            "reasoning": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.reasoning"
              }
            },
            "previous_response_id": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.previous_response_id"
              }
            },
            "store": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.store"
              }
            },
            "metadata": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.metadata"
              }
            },
            "stream": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.stream"
              }
            },
            "truncation": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.truncation"
              }
            },
            "user": {
              "$omitEmpty": {
                "$ref": "request.providerOptions.gway-responses.user"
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
        "id": "gway-image",
        "label": "创无界图片协议",
        "capabilities": [
          "image"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://api.chuangwujie.com",
        "requiresPublicMediaUrls": true,
        "auth": {
          "type": "bearer",
          "field": "apiKey"
        },
        "imageParameters": [
          {
            "name": "size",
            "label": "画幅 / 尺寸",
            "type": "string",
            "binding": "aspectRatio",
            "encoding": "pixels",
            "pricing": true
          },
          {
            "name": "imageResolution",
            "label": "分辨率",
            "type": "string",
            "binding": "resolution",
            "enabled": true,
            "pricing": true
          },
          {
            "name": "quality",
            "label": "图片质量",
            "type": "string",
            "binding": "quality",
            "pricing": true
          },
          {
            "name": "count",
            "label": "生成数量",
            "type": "integer",
            "binding": "imageCount",
            "min": 1,
            "max": 1,
            "step": 1,
            "default": 1
          }
        ],
        "parameters": [
          {
            "name": "model",
            "type": "string",
            "required": true,
            "mapping": "model",
            "description": "图片模型 ID。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt",
            "description": "图片提示词。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "images[].image_url",
            "description": "图生图按输入顺序提交公网 HTTPS 参考图。"
          },
          {
            "name": "imageCount",
            "type": "integer",
            "required": false,
            "mapping": "n",
            "description": "每个任务输出一张图片。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "size",
            "description": "比例或尺寸，语义按协议说明。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "size",
            "description": "宿主用所选分辨率和画幅解析像素尺寸。"
          },
          {
            "name": "quality",
            "type": "string",
            "required": false,
            "mapping": "quality",
            "description": "质量档位。"
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "provider-specific fields",
            "description": "插件命名空间内的厂商扩展字段。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/images/generations",
          "pathTemplate": {
            "$if": {
              "condition": {
                "$gt": [
                  {
                    "$len": {
                      "$ref": "request.images"
                    }
                  },
                  0
                ]
              },
              "then": "/v1/images/edits",
              "else": "/v1/images/generations"
            }
          },
          "contentType": "application/json",
          "body": {
            "model": {
              "$ref": "request.model"
            },
            "prompt": {
              "$ref": "request.prompt"
            },
            "size": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$lower": {
                          "$trim": {
                            "$ref": "request.aspectRatio"
                          }
                        }
                      },
                      [
                        "",
                        "auto"
                      ]
                    ]
                  },
                  "then": null,
                  "else": {
                    "$ref": "request.aspectRatio"
                  }
                }
              }
            },
            "quality": {
              "$omitEmpty": {
                "$if": {
                  "condition": {
                    "$in": [
                      {
                        "$lower": {
                          "$trim": {
                            "$ref": "request.quality"
                          }
                        }
                      },
                      [
                        "",
                        "auto"
                      ]
                    ]
                  },
                  "then": null,
                  "else": {
                    "$ref": "request.quality"
                  }
                }
              }
            },
            "response_format": "url",
            "n": 1,
            "async": true,
            "images": {
              "$omitEmpty": {
                "$map": {
                  "from": {
                    "$sortByOrder": {
                      "$ref": "request.images"
                    }
                  },
                  "as": "media",
                  "in": {
                    "image_url": {
                      "$ref": "media.url"
                    }
                  }
                }
              }
            }
          }
        },
        "response": {
          "images": {
            "$map": {
              "from": {
                "$ref": "response.data"
              },
              "as": "item",
              "in": {
                "url": {
                  "$omitEmpty": {
                    "$ref": "item.url"
                  }
                },
                "dataUrl": {
                  "$if": {
                    "condition": {
                      "$ref": "item.b64_json"
                    },
                    "then": {
                      "$concat": [
                        "data:image/png;base64,",
                        {
                          "$ref": "item.b64_json"
                        }
                      ]
                    },
                    "else": null
                  }
                }
              }
            }
          },
          "usage": {
            "$ref": "response.usage"
          },
          "errorPaths": [
            "error.message",
            "error.code"
          ],
          "messagePaths": [
            "error.message"
          ],
          "statusPaths": [
            "status"
          ],
          "taskIdPaths": [
            "id",
            "task_id"
          ]
        },
        "validations": [
          {
            "assert": {
              "$lte": [
                {
                  "$ref": "request.imageCount"
                },
                1
              ]
            },
            "message": "创无界图片协议每个任务生成一张，多张请通过画布分别提交。"
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.images"
                      },
                      "as": "media",
                      "where": {
                        "$eq": [
                          {
                            "$ref": "media.role"
                          },
                          "mask"
                        ]
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "创无界图生图只接受参考图片，此接口未提供独立蒙版字段。"
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.images"
                      },
                      "as": "media",
                      "where": {
                        "$not": {
                          "$publicHttpsUrl": {
                            "$ref": "media.url"
                          }
                        }
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "创无界图生图的参考图片需要可公开访问的 HTTPS 地址。"
          }
        ],
        "poll": {
          "method": "GET",
          "path": "/v1/images/generations/{{taskId}}",
          "pathTemplate": {
            "$if": {
              "condition": {
                "$gt": [
                  {
                    "$len": {
                      "$ref": "request.images"
                    }
                  },
                  0
                ]
              },
              "then": "/v1/images/edits/{{taskId}}",
              "else": "/v1/images/generations/{{taskId}}"
            }
          }
        }
      },
      {
        "id": "gway-video",
        "label": "创无界视频协议",
        "capabilities": [
          "video"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation",
          "agent"
        ],
        "baseUrl": "https://api.chuangwujie.com",
        "requiresPublicMediaUrls": true,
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
            "description": "视频模型 ID。"
          },
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt/content/input",
            "description": "视频提示词。"
          },
          {
            "name": "images",
            "type": "media[]",
            "required": false,
            "mapping": "references[] (image)",
            "description": "显式 role 图片输入。"
          },
          {
            "name": "videos",
            "type": "media[]",
            "required": false,
            "mapping": "references[] (video)",
            "description": "参考视频。"
          },
          {
            "name": "audios",
            "type": "media[]",
            "required": false,
            "mapping": "references[] (audio)",
            "description": "参考音频或音色。"
          },
          {
            "name": "duration",
            "type": "integer",
            "required": false,
            "mapping": "seconds",
            "description": "时长秒数。"
          },
          {
            "name": "aspectRatio",
            "type": "string",
            "required": false,
            "mapping": "aspect_ratio",
            "description": "画幅比例或尺寸。"
          },
          {
            "name": "resolution",
            "type": "string",
            "required": false,
            "mapping": "resolution",
            "description": "分辨率档位。"
          },
          {
            "name": "providerOptions",
            "type": "object",
            "required": false,
            "mapping": "provider-specific fields",
            "description": "仅在模型声明时显式传入 seed、fps、generate_audio、watermark。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/v1/videos",
          "contentType": "application/json",
          "body": {
            "$merge": [
              {
                "model": {
                  "$ref": "request.model"
                },
                "prompt": {
                  "$ref": "request.prompt"
                },
                "resolution": {
                  "$omitEmpty": {
                    "$lower": {
                      "$ref": "request.output.resolution"
                    }
                  }
                },
                "generate_audio": {
                  "$omitEmpty": {
                    "$ref": "request.providerOptions.gway-video.generate_audio"
                  }
                },
                "watermark": {
                  "$omitEmpty": {
                    "$ref": "request.providerOptions.gway-video.watermark"
                  }
                },
                "fps": {
                  "$omitEmpty": {
                    "$ref": "request.providerOptions.gway-video.fps"
                  }
                },
                "seed": {
                  "$omitEmpty": {
                    "$ref": "request.providerOptions.gway-video.seed"
                  }
                }
              },
              {
                "$if": {
                  "condition": {
                    "$ref": "bindings.legacyVideoEdit"
                  },
                  "then": {
                    "duration": {
                      "$omitEmpty": {
                        "$if": {
                          "condition": {
                            "$gt": [
                              {
                                "$ref": "request.output.duration"
                              },
                              0
                            ]
                          },
                          "then": {
                            "$ref": "request.output.duration"
                          },
                          "else": {
                            "$if": {
                              "condition": {
                                "$eq": [
                                  {
                                    "$ref": "request.extra.videoSeconds"
                                  },
                                  "-1"
                                ]
                              },
                              "then": -1,
                              "else": null
                            }
                          }
                        }
                      }
                    },
                    "ratio": "adaptive",
                    "n": 1,
                    "images": {
                      "$omitEmpty": {
                        "$map": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.images"
                            }
                          },
                          "as": "media",
                          "in": {
                            "url": {
                              "$ref": "media.url"
                            },
                            "name": {
                              "$omitEmpty": {
                                "$ref": "media.name"
                              }
                            },
                            "type": {
                              "$if": {
                                "condition": {
                                  "$eq": [
                                    {
                                      "$ref": "media.role"
                                    },
                                    "last_frame"
                                  ]
                                },
                                "then": "end_frame",
                                "else": {
                                  "$coalesce": [
                                    {
                                      "$ref": "media.role"
                                    },
                                    "reference_image"
                                  ]
                                }
                              }
                            }
                          }
                        }
                      }
                    },
                    "videos": {
                      "$omitEmpty": {
                        "$map": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.videos"
                            }
                          },
                          "as": "media",
                          "in": {
                            "url": {
                              "$ref": "media.url"
                            },
                            "name": {
                              "$omitEmpty": {
                                "$ref": "media.name"
                              }
                            }
                          }
                        }
                      }
                    },
                    "audios": {
                      "$omitEmpty": {
                        "$map": {
                          "from": {
                            "$sortByOrder": {
                              "$ref": "request.audios"
                            }
                          },
                          "as": "media",
                          "in": {
                            "url": {
                              "$ref": "media.url"
                            },
                            "name": {
                              "$omitEmpty": {
                                "$ref": "media.name"
                              }
                            }
                          }
                        }
                      }
                    }
                  },
                  "else": {
                    "seconds": {
                      "$ref": "request.output.duration"
                    },
                    "aspect_ratio": {
                      "$omitEmpty": {
                        "$ref": "request.output.aspectRatio"
                      }
                    },
                    "references": {
                      "$omitEmpty": {
                        "$concatArrays": [
                          {
                            "$map": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.images"
                                }
                              },
                              "as": "media",
                              "in": {
                                "type": "image",
                                "role": {
                                  "$if": {
                                    "condition": {
                                      "$in": [
                                        {
                                          "$ref": "media.role"
                                        },
                                        [
                                          "first_frame",
                                          "last_frame"
                                        ]
                                      ]
                                    },
                                    "then": {
                                      "$ref": "media.role"
                                    },
                                    "else": "reference"
                                  }
                                },
                                "source": {
                                  "$ref": "media.url"
                                }
                              }
                            }
                          },
                          {
                            "$map": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.videos"
                                }
                              },
                              "as": "media",
                              "in": {
                                "type": "video",
                                "role": "reference",
                                "source": {
                                  "$ref": "media.url"
                                }
                              }
                            }
                          },
                          {
                            "$map": {
                              "from": {
                                "$sortByOrder": {
                                  "$ref": "request.audios"
                                }
                              },
                              "as": "media",
                              "in": {
                                "type": "audio",
                                "role": "reference",
                                "source": {
                                  "$ref": "media.url"
                                }
                              }
                            }
                          }
                        ]
                      }
                    },
                    "omni_reference_task_type": {
                      "$omitEmpty": {
                        "$if": {
                          "condition": {
                            "$eq": [
                              {
                                "$ref": "request.operation"
                              },
                              "extend"
                            ]
                          },
                          "then": "extend",
                          "else": null
                        }
                      }
                    }
                  }
                }
              }
            ]
          },
          "pathTemplate": {
            "$if": {
              "condition": {
                "$ref": "bindings.legacyVideoEdit"
              },
              "then": "/v1/video/edits",
              "else": "/v1/videos"
            }
          }
        },
        "poll": {
          "method": "GET",
          "path": "/v1/videos/{{taskId}}",
          "pathTemplate": {
            "$if": {
              "condition": {
                "$in": [
                  {
                    "$ref": "request.operation"
                  },
                  [
                    "edit",
                    "inpaint",
                    "replace_element",
                    "camera_motion",
                    "style_transfer"
                  ]
                ]
              },
              "then": "/v1/video/generations/{{taskId}}",
              "else": "/v1/videos/{{taskId}}"
            }
          },
          "intervalSeconds": 10
        },
        "response": {
          "taskIdPaths": [
            "id",
            "task_id"
          ],
          "statusPaths": [
            "status"
          ],
          "videos": {
            "$if": {
              "condition": {
                "$eq": [
                  {
                    "$ref": "response.status"
                  },
                  "completed"
                ]
              },
              "then": {
                "$coalesce": [
                  {
                    "$ref": "response.video_url"
                  },
                  {
                    "$ref": "response.result_urls"
                  },
                  {
                    "$ref": "response.metadata.url"
                  }
                ]
              },
              "else": null
            }
          },
          "messagePaths": [
            "error.message",
            "message"
          ],
          "errorPaths": [
            "error.code",
            "error.message"
          ],
          "resultEphemeral": true
        },
        "requestBindings": [
          {
            "name": "legacyVideoEdit",
            "value": {
              "$in": [
                {
                  "$ref": "request.operation"
                },
                [
                  "edit",
                  "inpaint",
                  "replace_element",
                  "camera_motion",
                  "style_transfer"
                ]
              ]
            }
          }
        ],
        "validations": [
          {
            "assert": {
              "$or": [
                {
                  "$ref": "bindings.legacyVideoEdit"
                },
                {
                  "$gt": [
                    {
                      "$ref": "request.output.duration"
                    },
                    0
                  ]
                }
              ]
            },
            "message": "创无界视频协议需要填写大于零的时长（秒）。"
          },
          {
            "assert": {
              "$eq": [
                {
                  "$len": {
                    "$filter": {
                      "from": {
                        "$ref": "request.inputs"
                      },
                      "as": "media",
                      "where": {
                        "$not": {
                          "$publicMediaUrl": {
                            "$ref": "media.url"
                          }
                        }
                      }
                    }
                  }
                },
                0
              ]
            },
            "message": "创无界视频协议的参考素材需要可公开访问的 HTTP(S) 地址。"
          }
        ]
      }
    ]
  }
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
